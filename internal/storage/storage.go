package storage

import "context"

// Storage хранит сокращенные URL и возвращает исходные URL по ключу.
type Storage interface {
	Read(ctx context.Context, key string) (string, error)
	Write(ctx context.Context, key, val string) error
}
