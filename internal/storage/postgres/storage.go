package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

const (
	urlsSchema               = "public"
	urlsTable                = "urls"
	urlsTableName            = urlsSchema + "." + urlsTable
	shortURLUniqueConstraint = "urls_short_url_key"

	readURLQuery = `
		SELECT original_url
		FROM ` + urlsTableName + `
		WHERE short_url = $1
	`
	// Чтобы передавать данные в БД только 1 раз, заюзаем CTE: данные будут передаваться только для него,
	// а оттуда - переиспользоваться во всем выражении.
	// unnest(..., ...) AS t(..., ...) работает, как zip в пайтоне, распаковывая массивы поэлементно
	// и заполняя строки во временной таблице "t".
	// Далее из "input" мы выполняем INSERT в целевую таблицу с ON CONFLICT DO NOTHING. При этом RETURNING нам вернет
	// только те строки, которые реально вставились!
	// Затем мы делаем двойной SELECT:
	// 1) берем данные из "inserted" с явным флагом "true" (вставка реально была сделана)
	// 2) добавляем через UNION ALL (там заведомо нет дубликатов, поэтому нам не нужен более дорогой UNION)
	//    существующие записи из целевой таблицы для наших запрошенных URL.
	//    NOTE!!! Второй SELECT не увидит только что вставленные нами записи. В PostgreSQL изменяющий данные CTE
	//    и основной запрос работают с одним снимком данных (snapshot). Изменения, выполненные внутри "inserted",
	//    доступны остальным частям этого statement через RETURNING, но не через повторное чтение основной таблицы.
	//    Этим мы и пользуемся, поэтому тут явно добавляем флаг "false" (эти записи не были вставлены, а уже были в БД).
	writeURLsQuery = `
		WITH input AS (
			SELECT short_url, original_url
			FROM unnest($1::text[], $2::text[]) AS t(short_url, original_url)
		), inserted AS (
			INSERT INTO ` + urlsTableName + ` (short_url, original_url)
			SELECT short_url, original_url FROM input ORDER BY original_url
			ON CONFLICT (original_url) DO NOTHING
			RETURNING original_url, short_url
		)
		SELECT original_url, short_url, true FROM inserted
		UNION ALL
		SELECT original_url, short_url, false
		FROM ` + urlsTableName + `
		WHERE original_url IN (SELECT original_url FROM input)
	`
	readExistingQuery = `SELECT original_url, short_url, false FROM ` + urlsTableName + ` WHERE original_url = ANY($1::text[])`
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
func (s *Storage) Read(ctx context.Context, shortID string) (string, error) {
	var originalURL string
	if err := s.pool.QueryRow(ctx, readURLQuery, shortID).Scan(&originalURL); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", storage.ErrNotExists
		}
		return "", fmt.Errorf("read URL from postgres: %w", err)
	}

	return originalURL, nil
}

// Write сохраняет новую ссылку, не перезаписывая существующий короткий идентификатор.
func (s *Storage) Write(ctx context.Context, shortID, originalURL string) (storage.WriteResult, error) {
	results, err := s.WriteBatch(ctx, []storage.BatchItem{{ShortID: shortID, OriginalURL: originalURL}})
	return results[originalURL], err
}

// WriteBatch записывает пакет ссылок в одной транзакции.
// NOTE!!! Возвращаем ошибку именованным результатом, иначе deferred-функция для tx.Rollback
// не изменит возвращаемое значение. Это особенность работы функций в Go.
func (s *Storage) WriteBatch(ctx context.Context, items []storage.BatchItem) (results map[string]storage.WriteResult, err error) {
	// При READ COMMITTED следующая команда получит свежий снимок после конкурентной вставки.
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("begin URL batch transaction: %w", err)
	}

	defer func() {
		rollbackErr := tx.Rollback(ctx)
		if rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			if err == nil {
				err = rollbackErr
			} else {
				err = errors.Join(err, rollbackErr)
			}
		}
	}()

	// CopyFromRows принимал [][]any, где каждый []any{shortID, originalURL} задавал строку.
	// Для unnest передаем две колонки: элементы на одинаковых позициях будут развернуты в строку временной таблицы.
	shortIDs, originals := make([]string, len(items)), make([]string, len(items))
	for i, item := range items {
		shortIDs[i], originals[i] = item.ShortID, item.OriginalURL
	}
	results = make(map[string]storage.WriteResult, len(items))
	rows, err := tx.Query(ctx, writeURLsQuery, shortIDs, originals)
	if err == nil {
		err = collectResults(rows, results)
	} else {
		// Если получили ошибку из-за неуникальности short_url, возвращаем ее, и тогда будем перегенерировать ID.
		if isShortURLConflict(err) {
			return nil, storage.ErrAlreadyExists
		}
		return nil, fmt.Errorf("write URL batch to postgres: %w", err)
	}

	// Подстраховка: теоретически ON CONFLICT мог увидеть строку другой транзакции, еще не видимую SELECT внутри CTE.
	// Тогда получится, что original_url + short_url и пропадет из RETURNING, и не вернется из второго SELECT.
	// Если такое произошло, дозапрашиваем недостающие.
	var missing []string
	for _, original := range originals {
		if _, ok := results[original]; !ok {
			missing = append(missing, original)
		}
	}
	if len(missing) > 0 {
		rows, err := tx.Query(ctx, readExistingQuery, missing)
		if err == nil {
			err = collectResults(rows, results)
		}
		if err != nil {
			return nil, fmt.Errorf("read concurrent URL inserts: %w", err)
		}
		for _, original := range missing {
			if _, ok := results[original]; !ok {
				return nil, errors.New("incomplete postgres URL batch")
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit URL batch: %w", err)
	}
	return results, nil
}

// collectResults собирает результат запроса в мапу, где ключ - сокращаемый URL, значение - результат вставки записи.
func collectResults(rows pgx.Rows, results map[string]storage.WriteResult) error {
	defer rows.Close()
	for rows.Next() {
		var original string
		var result storage.WriteResult
		if err := rows.Scan(&original, &result.ShortID, &result.Created); err != nil {
			return err
		}
		results[original] = result
	}
	return rows.Err()
}

// isShortURLConflict определяет, вызвана ли ошибка вставки сработкой ограничения уникальности short_url.
func isShortURLConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) &&
		pgErr.Code == pgerrcode.UniqueViolation &&
		pgErr.ConstraintName == shortURLUniqueConstraint
}
