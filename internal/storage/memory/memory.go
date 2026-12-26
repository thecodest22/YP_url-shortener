package memory

import (
	"context"
	"maps"
	"sync"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

// Storage - хранилище сокращенных URL'ов в памяти.
type Storage struct {
	mu   sync.Mutex // Инициализировать не нужно, zero value уже рабочий!
	urls map[string]string
}

// New - инициализирует хранилище сокращенных URL'ов в памяти.
func New() *Storage {
	return &Storage{
		urls: make(map[string]string),
	}
}

// Write - записывает значение по ключу.
// storage.ErrAlreadyExists - если в хранилище уже есть запись под таким ключом.
func (s *Storage) Write(_ context.Context, key, val string) error {
	// Блочим на запись, иначе будут конфликты между потоками!
	s.mu.Lock()
	defer s.mu.Unlock()

	// Проверяем, не существует ли уже запись с таким ключом.
	if _, exists := s.urls[key]; exists {
		return storage.ErrAlreadyExists
	}

	// Если все ОК, пишем значение.
	s.urls[key] = val
	return nil
}

// WriteBatch атомарно записывает пакет новых ссылок.
func (s *Storage) WriteBatch(_ context.Context, items []storage.BatchItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Складываем записи во временную мапу, чтобы до завершения проверки не менять основное хранилище.
	// Так проверяем уникальность и среди существующих записей в мапе-хранилище, и среди самого batch.
	pending := make(map[string]string, len(items))
	for _, item := range items {
		if _, exists := s.urls[item.Key]; exists {
			return storage.ErrAlreadyExists
		}
		if _, exists := pending[item.Key]; exists {
			return storage.ErrAlreadyExists
		}
		pending[item.Key] = item.Value
	}

	// Только если ошибок нет, обновляем мапу-хранилище наполненной батч-мапой - получаем атомарность записи.
	// Mutex все еще удерживается, поэтому копирование происходит атомарно для остальных методов Storage.
	maps.Copy(s.urls, pending)
	return nil
}

// Read - читает значение по ключу.
// Пустая строка и storage.ErrNotExists - если значение не найдено.
func (s *Storage) Read(_ context.Context, key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	val, exists := s.urls[key]
	if !exists {
		return "", storage.ErrNotExists
	}

	return val, nil
}
