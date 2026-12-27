package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

const (
	idLen      = 8  // Длина ключа, возвращаемого на фронт
	retriesMax = 10 // Количество попыток записи в хранилище
)

// BatchValidationError связывает ошибку валидации с индексом элемента batch.
type BatchValidationError struct {
	Index int
	Err   error
}

// BatchValidationErrors содержит ошибки бизнес-валидации всех некорректных элементов.
type BatchValidationErrors []BatchValidationError

// Error возвращает строковое представление для всего слайса ошибок (подход, аналогичный validator.ValidationErrors).
func (e BatchValidationErrors) Error() string {
	parts := make([]string, 0, len(e))
	for _, item := range e {
		parts = append(parts, fmt.Sprintf("item %d: %v", item.Index, item.Err))
	}
	return strings.Join(parts, "; ")
}

// Unwrap позволяет errors.Is/As искать ошибки внутри агрегированного результата.
func (e BatchValidationErrors) Unwrap() []error {
	errs := make([]error, 0, len(e))
	for _, item := range e {
		errs = append(errs, item.Err)
	}
	return errs
}

// URLShortener - сервис для сокращения URL.
type URLShortener struct {
	storage storage.Storage
}

// NewURLShortener - создает структуру сервиса.
func NewURLShortener(storage storage.Storage) *URLShortener {
	return &URLShortener{storage: storage}
}

// Shorten - выполняет сокращение URL, возвращает ID записи для последующего резолва.
// ErrIDGenerationExhausted - после всех попыток не удалось сгенерировать уникальный ID для хранения.
// ErrInvalidURL - передан невалидный URL.
func (s *URLShortener) Shorten(ctx context.Context, original string) (string, error) {
	if err := validateURL(original); err != nil {
		return "", err
	}

	for range retriesMax {
		idGen := generateID(idLen)

		err := s.storage.Write(ctx, idGen, original)
		if err != nil {
			if errors.Is(err, storage.ErrAlreadyExists) {
				continue
			}
			return "", fmt.Errorf("service url shorten failed: %w", err)
		}
		return idGen, nil
	}

	return "", ErrIDGenerationExhausted
}

// ShortenBatch сокращает пакет URL, сохраняя порядок результатов.
func (s *URLShortener) ShortenBatch(ctx context.Context, originals []string) ([]string, error) {
	// Применим type assertion, чтобы убедиться, что здесь интерфейс BatchStorage, а не простой Storage.
	batchStorage, ok := s.storage.(storage.BatchStorage)
	if !ok {
		return nil, errors.New("storage does not support batch writes")
	}

	if len(originals) == 0 {
		return nil, errors.New("batch must not be empty")
	}

	// На уровне валидации запроса мы применили тэг "url", но там транспортная структурная валидация,
	// а здесь более строгая бизнесовая - допускаем только определенные протоколы и т.д.
	// Собираем ошибки в массив, чтобы отдавать на фронт единым сообщением - так же, как и при транспортной валидации.
	var validationErrors BatchValidationErrors
	for i, original := range originals {
		if err := validateURL(original); err != nil {
			validationErrors = append(validationErrors, BatchValidationError{Index: i, Err: err})
		}
	}
	if len(validationErrors) > 0 {
		return nil, validationErrors
	}

	// Т.к. нам нужна атомарная запись, то генерим ID для каждого элемента всей пачки и пытаемся вставить.
	// В случае неудачной вставки из-за неуникальности ID генерим все ID заново.
	for range retriesMax {
		ids := make([]string, len(originals))
		items := make([]storage.BatchItem, len(originals))
		for i, original := range originals {
			ids[i] = generateID(idLen)
			items[i] = storage.BatchItem{Key: ids[i], Value: original}
		}

		if err := batchStorage.WriteBatch(ctx, items); err != nil {
			if errors.Is(err, storage.ErrAlreadyExists) {
				continue
			}
			return nil, fmt.Errorf("service URL batch shorten failed: %w", err)
		}

		return ids, nil
	}

	return nil, ErrIDGenerationExhausted
}

// Resolve - получить значение оригинального URL по ID.
// ErrURLNotFound - если не нашли записи с таким ID.
func (s *URLShortener) Resolve(ctx context.Context, id string) (string, error) {
	// Если заведомо невалидный ID, не идем в storage, а сразу отдаем ошибку, будто не нашли.
	if !isIDValid(id) {
		return "", ErrURLNotFound
	}

	res, err := s.storage.Read(ctx, id)
	if err != nil {
		if errors.Is(err, storage.ErrNotExists) {
			return "", ErrURLNotFound
		}
		return "", fmt.Errorf("service url resolve failed: %w", err)
	}

	return res, nil
}
