package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// DefaultMigrationsDir - путь к SQL-миграциям при запуске из корня репозитория.
const DefaultMigrationsDir = "internal/storage/postgres/migrations"

// Импорт stdlib ниже нужен как регистрация драйвера pgx для database/sql (там срабатывает init-функция).
// Сам runtime-код продолжает использовать native pgxpool.

// Migrate применяет все непримененные миграции PostgreSQL.
func Migrate(ctx context.Context, dsn, migrationsDir string) (err error) {
	// Получаем пул БД, указывая драйвер (он уже зареган благодаря импорту stdlib) и подключение к БД.
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("open migration database: %w", err)
	}

	defer func() {
		if closeErr := db.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close migration database: %w", closeErr)
		}
	}()

	// Создаем файловую систему из папки с миграциями. Оттуда провайдер будет читать файлы миграции.
	migrationFS := os.DirFS(migrationsDir)

	// Создаем провайдер гуся, указывая диалект, пул и откуда читать миграции.
	// Провайдер собственно выполняет действия с миграциями.
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrationFS)
	if err != nil {
		return fmt.Errorf("create migration provider: %w", err)
	}

	// Запускаем применение миграций. Для каждой миграции создается собственная транзакция. Если очередная упадет,
	// удачные все равно останутся примененными.
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	return nil
}
