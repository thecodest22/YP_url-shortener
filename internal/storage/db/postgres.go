package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPostgresPool создает потокобезопасный пул подключений к Postgres.
// NOTE: Проверка фактического соединения с БД не проводится.
func NewPostgresPool(ctx context.Context, cfg PostgresConfig) (*pgxpool.Pool, error) {
	if cfg.DSN == "" {
		return nil, errors.New("DSN is required")
	}

	// Получаем структуру библиотечного конфига путем парсинга DSN-строки.
	// Затем можем добавить к этому объекту нужные нам настройки (размер пула и т.д.).
	config, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, errors.New("failed to parse DSN")
	}

	dbpool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, errors.New("failed to create database pool")
	}

	return dbpool, nil
}
