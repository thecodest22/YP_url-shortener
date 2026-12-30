# Подхватываем переменные из .env (KEY=value - валидный синтаксис для make).
# Это вместо того, чтобы выполнять "set -a; source .env; set +a".
# Минус перед "include" - игнорировать отсутствие файла. Тогда сервис запустится без этих переменных среды,
# а его конфиги установятся по настроенным приоритетам: дефолты - yaml - CLI
-include deploy/.env

# Объявляем все подхваченные переменные экспортируемыми в окружение команд.
# Иначе make будет знать про них, а дочерние процессы (например, go run) - нет.
export

# Стандартная инструкция, чтобы не было конфликтов, если появятся файлы с такими именами.
.PHONY: run test lint goose-status goose-up goose-one goose-down

.DEFAULT_GOAL := help

goose-down: ## Откатить последнюю миграцию
	goose -dir internal/storage/postgres/migrations postgres "$$DATABASE_DSN" down

goose-one: ## Применить миграции пошагово
	goose -dir internal/storage/postgres/migrations postgres "$$DATABASE_DSN" up-by-one

goose-status: ## Показать статус миграций
	goose -dir ./internal/storage/postgres/migrations postgres "$$DATABASE_DSN" status

goose-up: ## Применить все миграции
	goose -dir internal/storage/postgres/migrations postgres "$$DATABASE_DSN" up

help: ## Показать справку
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-15s\033[0m %s\n", $$1, $$2}'

lint: ## Запустить линтер Go
	go vet ./...
	gofmt -l .

run: ## Запустить приложение
	go run ./cmd/shortener

test: ## Запустить тесты
	go test -mod=readonly -count=1 ./...
