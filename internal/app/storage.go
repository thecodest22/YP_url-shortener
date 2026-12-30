package app

import (
	"context"

	"github.com/thecodest22/YP_url-shortener/internal/config"
	"github.com/thecodest22/YP_url-shortener/internal/handler"
	"github.com/thecodest22/YP_url-shortener/internal/storage"
	"github.com/thecodest22/YP_url-shortener/internal/storage/file"
	"github.com/thecodest22/YP_url-shortener/internal/storage/memory"
	"github.com/thecodest22/YP_url-shortener/internal/storage/postgres"
)

type storageResources struct {
	storage storage.Storage
	pinger  handler.Pinger
	close   func()
}

// newStorage выбирает хранилище по приоритету PostgreSQL, файла и памяти.
func newStorage(ctx context.Context, cfg config.Config) (storageResources, error) {
	// Если был передан DSN для подключения к Постгресу, выполняем миграции, создаем пул и БД-хранилище.
	// Для закрытия хранилища используем родной метод пула.
	if cfg.Postgres.DSN != "" {
		if err := postgres.Migrate(ctx, cfg.Postgres.DSN, postgres.DefaultMigrationsDir); err != nil {
			return storageResources{}, err
		}

		pool, err := postgres.NewPool(ctx, cfg.Postgres)
		if err != nil {
			return storageResources{}, err
		}

		return storageResources{
			storage: postgres.NewStorage(pool),
			pinger:  pool,
			close:   pool.Close,
		}, nil
	}

	// Если DSN не был указан, но был указан путь к файлу, используем файловое хранилище.
	// Ему не нужно специальной функции закрытия на уровне хранилища (закрытие файла выполняется каждый раз при записи
	// внутри логики Write), поэтому для storageResources.close передаем пустую функцию.
	if cfg.FileStorage.Path != "" {
		fileStorage, err := file.New(cfg.FileStorage)
		if err != nil {
			return storageResources{}, err
		}

		return storageResources{
			storage: fileStorage,
			close:   func() {},
		}, nil
	}

	// Если нет ни DSN для БД, ни пути к файлу, то используем хранилище в памяти.
	// Ему тоже не нужна функция закрытия.
	return storageResources{
		storage: memory.New(),
		close:   func() {},
	}, nil
}
