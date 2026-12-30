package storage

import "context"

// WriteResult содержит фактический ID ссылки и признак создания в текущей операции.
type WriteResult struct {
	ShortID string
	Created bool
}

// Storage хранит сокращенные ссылки и возвращает исходные URL по короткому ID.
type Storage interface {
	Read(ctx context.Context, shortID string) (string, error)
	Write(ctx context.Context, shortID, originalURL string) (WriteResult, error)
}

// BatchItem содержит исходный URL и предложенный короткий ID для новой ссылки.
type BatchItem struct {
	ShortID     string
	OriginalURL string
}

// BatchStorage добавляет к обычному хранилищу атомарную пакетную запись (встраивание интерфейсов).
type BatchStorage interface {
	Storage
	// WriteBatch возвращает один результат на каждый уникальный исходный URL.
	WriteBatch(ctx context.Context, items []BatchItem) (map[string]WriteResult, error)
}
