package memory

import (
	"context"
	"maps"
	"sync"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

// Storage - хранилище сокращенных URL'ов в памяти.
type Storage struct {
	mu        sync.Mutex // Инициализировать не нужно, zero value уже рабочий!
	urls      map[string]string
	originals map[string]string
}

// New - инициализирует хранилище сокращенных URL'ов в памяти.
func New() *Storage {
	return &Storage{
		urls:      make(map[string]string),
		originals: make(map[string]string), // Обратный индекс, т.к. по ТЗ нужно обеспечить уникальность URL.
	}
}

// Write - записывает значение по ключу.
// storage.ErrAlreadyExists - если в хранилище уже есть запись под таким ключом.
func (s *Storage) Write(_ context.Context, shortID, originalURL string) (storage.WriteResult, error) {
	// Блочим на запись, иначе будут конфликты между потоками!
	s.mu.Lock()
	defer s.mu.Unlock()

	// По ТЗ, если такой сокращаемый URL уже есть в хранилище, возвращаем готовый результат для него.
	if existing, ok := s.originals[originalURL]; ok {
		return storage.WriteResult{ShortID: existing}, nil
	}
	// Проверяем, не существует ли уже запись с таким ключом.
	if _, exists := s.urls[shortID]; exists {
		return storage.WriteResult{}, storage.ErrAlreadyExists
	}

	// Если все ОК, пишем значение.
	s.urls[shortID] = originalURL
	s.originals[originalURL] = shortID
	return storage.WriteResult{ShortID: shortID, Created: true}, nil
}

// Restore сохраняет все старые ключи, но для повторного сокращения выбирает первый.
func (s *Storage) Restore(shortID, originalURL string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Если сгенеренный ID уже есть в индексе, отдаем ошибку, а вызывающий решит, что делать.
	if _, exists := s.urls[shortID]; exists {
		return storage.ErrAlreadyExists
	}
	s.urls[shortID] = originalURL

	// Дописываем в индекс пару "сокращаемый URL": "ID", если такого ключа еще нет.
	if _, exists := s.originals[originalURL]; !exists {
		s.originals[originalURL] = shortID
	}

	return nil
}

// WriteBatch атомарно записывает пакет новых ссылок.
func (s *Storage) WriteBatch(ctx context.Context, items []storage.BatchItem) (map[string]storage.WriteResult, error) {
	return s.WriteBatchWith(ctx, items, nil)
}

// WriteBatchWith вызывает persist-storage-функцию только для новых записей до обновления индексов.
// Вызов выполняется под блокировкой: persist не должен обращаться к этому хранилищу.
func (s *Storage) WriteBatchWith(
	ctx context.Context,
	items []storage.BatchItem,
	persist func([]storage.BatchItem) error,
) (map[string]storage.WriteResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// На случай отмены запроса или таймаута контекста.
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Складываем записи во временную мапу, чтобы до завершения проверки не менять основное хранилище.
	// Так проверяем уникальность и среди существующих записей в мапе-хранилище, и среди самого batch.
	// results - мапа "OriginalURL: WriteResult"
	pending := make(map[string]string, len(items))              // "ShortID: OriginalURL" - для проверки среди батча
	results := make(map[string]storage.WriteResult, len(items)) // "OriginalURL: WriteResult" - выходной результат
	var fresh []storage.BatchItem                               // Элементы для дозаписи в persist-хранилище
	for _, item := range items {
		// Если такой URL уже обработан, пропускаем итерацию.
		if _, ok := results[item.OriginalURL]; ok {
			continue
		}

		// Если в индексе хранилища уже есть такой URL, добавляем в результат существующий ID
		// вместо того, что был сгенерен и передан на входе. При этом флаг выполнения записи останется false.
		if shortID, ok := s.originals[item.OriginalURL]; ok {
			results[item.OriginalURL] = storage.WriteResult{ShortID: shortID}
			continue
		}

		// Если сгенеренный ID уже есть в индексе хранилища, либо повторяется в батче, отдаем ошибку - на перегенерацию.
		if _, exists := s.urls[item.ShortID]; exists {
			return nil, storage.ErrAlreadyExists
		}
		if _, exists := pending[item.ShortID]; exists {
			return nil, storage.ErrAlreadyExists
		}
		pending[item.ShortID] = item.OriginalURL
		results[item.OriginalURL] = storage.WriteResult{ShortID: item.ShortID, Created: true}

		// Если передана функция дозаписи, добавляем новые элементы для дозаписи в persist-storage.
		if persist != nil {
			fresh = append(fresh, item)
		}
	}
	if len(fresh) > 0 && persist != nil {
		if err := persist(fresh); err != nil {
			return nil, err
		}
	}

	// Только если ошибок нет, обновляем мапу-хранилище наполненной батч-мапой - получаем атомарность записи.
	// Mutex все еще удерживается, поэтому копирование происходит атомарно для остальных методов Storage.
	maps.Copy(s.urls, pending)
	for shortID, originalURL := range pending {
		s.originals[originalURL] = shortID
	}
	return results, nil
}

// Read - читает значение по ключу.
// Пустая строка и storage.ErrNotExists - если значение не найдено.
func (s *Storage) Read(_ context.Context, shortID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	originalURL, exists := s.urls[shortID]
	if !exists {
		return "", storage.ErrNotExists
	}

	return originalURL, nil
}
