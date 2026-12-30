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

// ShortenResult содержит ID ссылки и признак ее создания в текущем вызове.
// Для всех повторов одного URL в пакете значение Created одинаково.
type ShortenResult struct {
	ShortID string
	Created bool
}

// Shorten сокращает URL. Для уже известного URL возвращает прежний ID и Created=false без ошибки.
// ErrIDGenerationExhausted - после всех попыток не удалось сгенерировать уникальный ID для хранения.
// ErrInvalidURL - передан невалидный URL.
func (s *URLShortener) Shorten(ctx context.Context, original string) (ShortenResult, error) {
	if err := validateURL(original); err != nil {
		return ShortenResult{}, err
	}

	for range retriesMax {
		idGen := generateID(idLen)

		// Выполняем запись с возвратом результата, который имеет флаг, действительно ли была произведена запись.
		result, err := s.storage.Write(ctx, idGen, original)
		if err != nil {
			if errors.Is(err, storage.ErrAlreadyExists) {
				continue
			}
			return ShortenResult{}, fmt.Errorf("service url shorten failed: %w", err)
		}

		return ShortenResult{ShortID: result.ShortID, Created: result.Created}, nil
	}

	return ShortenResult{}, ErrIDGenerationExhausted
}

// ShortenBatch сокращает пакет URL, сохраняя порядок результатов.
func (s *URLShortener) ShortenBatch(ctx context.Context, originals []string) ([]ShortenResult, error) {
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

	// Сгенерированные ID - только кандидаты. Для повторов хранилище вернет уже существующий ID.
	// В случае неудачной вставки из-за неуникальности ID генерим все ID заново.
	for range retriesMax {
		items := make([]storage.BatchItem, len(originals))
		for i, original := range originals {
			items[i] = storage.BatchItem{ShortID: generateID(idLen), OriginalURL: original}
		}

		saved, err := batchStorage.WriteBatch(ctx, items)
		if err != nil {
			if errors.Is(err, storage.ErrAlreadyExists) {
				continue
			}
			return nil, fmt.Errorf("service URL batch shorten failed: %w", err)
		}

		// Для каждого запрошенного URL возвращаем результат в том же порядке, что и на входе.
		result := make([]ShortenResult, len(originals))
		for i, original := range originals {
			// Дополнительно проверяем, что для каждого запрошенного URL был получен результат.
			entry, ok := saved[original]
			if !ok || entry.ShortID == "" {
				return nil, fmt.Errorf("missing short ID for item %d", i)
			}
			result[i] = ShortenResult{ShortID: entry.ShortID, Created: entry.Created}
		}
		return result, nil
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
