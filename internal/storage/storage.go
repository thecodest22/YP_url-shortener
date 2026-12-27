package storage

import "context"

// Storage хранит сокращенные URL и возвращает исходные URL по ключу.
type Storage interface {
	Read(ctx context.Context, key string) (string, error)
	Write(ctx context.Context, key, val string) error
}

// BatchItem содержит одну запись для пакетной записи в хранилище.
type BatchItem struct {
	Key   string
	Value string
}

// BatchStorage добавляет к обычному хранилищу атомарную пакетную запись (встраивание интерфейсов).
type BatchStorage interface {
	Storage
	WriteBatch(ctx context.Context, items []BatchItem) error
}
