package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

const uniqueViolationCode = "23505"

const (
	readURLQuery = `
		SELECT original_url
		FROM urls
		WHERE short_url = $1
	`
	writeURLQuery = `
		INSERT INTO urls (short_url, original_url)
		VALUES ($1, $2)
	`
)

// Storage сохраняет сокращенные URL в PostgreSQL.
type Storage struct {
	pool *pgxpool.Pool
}

// NewStorage создает хранилище, использующее переданный пул PostgreSQL.
func NewStorage(pool *pgxpool.Pool) *Storage {
	return &Storage{pool: pool}
}

// Read возвращает исходный URL по короткому идентификатору.
func (s *Storage) Read(ctx context.Context, key string) (string, error) {
	var originalURL string
	if err := s.pool.QueryRow(ctx, readURLQuery, key).Scan(&originalURL); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", storage.ErrNotExists
		}
		return "", fmt.Errorf("read URL from postgres: %w", err)
	}

	return originalURL, nil
}

// Write сохраняет новую ссылку, не перезаписывая существующий короткий идентификатор.
func (s *Storage) Write(ctx context.Context, key, val string) error {
	if _, err := s.pool.Exec(ctx, writeURLQuery, key, val); err != nil {
		if isUniqueViolation(err) {
			return storage.ErrAlreadyExists
		}
		return fmt.Errorf("write URL to postgres: %w", err)
	}

	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode
}
