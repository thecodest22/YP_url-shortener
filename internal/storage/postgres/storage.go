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
	urlsSchema    = "public"
	urlsTable     = "urls"
	urlsTableName = urlsSchema + "." + urlsTable

	readURLQuery = `
		SELECT original_url
		FROM ` + urlsTableName + `
		WHERE short_url = $1
	`
	writeURLQuery = `
		INSERT INTO ` + urlsTableName + ` (short_url, original_url)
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

// WriteBatch записывает пакет ссылок в одной транзакции.
// NOTE!!! Возвращаем ошибку именованным результатом, иначе deferred-функция для tx.Rollback
// не изменит возвращаемое значение. Это особенность работы функций в Go.
func (s *Storage) WriteBatch(ctx context.Context, items []storage.BatchItem) (err error) {
	// Объявляем транзакцию. На самом деле, в нашей реализации она не обязательна, т.к. мы юзаем CopyFrom,
	// а он и так работает внутри транзакции. Но оставим паттерн Begin - Commit - deferred-Rollback для образца.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin URL batch transaction: %w", err)
	}

	defer func() {
		rollbackErr := tx.Rollback(ctx)
		if !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			if err == nil {
				err = rollbackErr
			} else {
				err = errors.Join(err, rollbackErr)
			}
		}
	}()

	// Преобразуем входные данные в формат, подходящий для pgx.CopyFromRows.
	// Он ждет [][]any, т.е. слайс слайсов с произвольными значениями. Каждый такой слайс - []any{123, "foo", true},
	// а pgx.CopyFromRows сам замапит типы под типы Postgres. В нашем случае мы берем нужные нам поля
	// из каждого storage.BatchItem и добавляем в слайс []any{"abc123", "https://ya.ru"}
	// в соответствии с порядком колонок, передаваемым в tx.CopyFrom.
	rows := make([][]any, 0, len(items))
	for _, item := range items {
		rows = append(rows, []any{item.Key, item.Value})
	}
	if _, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{urlsSchema, urlsTable}, // Схема и имя таблицы
		[]string{"short_url", "original_url"}, // Имена и порядок колонок
		pgx.CopyFromRows(rows),
	); err != nil {
		if isUniqueViolation(err) {
			return storage.ErrAlreadyExists
		}
		return fmt.Errorf("write URL batch to postgres: %w", err)
	}

	// Коммитим (не обязательно, т.к. используем CopyFrom).
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit URL batch: %w", err)
	}

	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode
}
