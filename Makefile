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

run:
	go run ./cmd/shortener

test:
	go test -mod=readonly -count=1 ./...

lint:
	go vet ./...
	gofmt -l .

goose-status:
	goose -dir ./internal/storage/postgres/migrations postgres "$$DATABASE_DSN" status

goose-up:
	goose -dir internal/storage/postgres/migrations postgres "$$DATABASE_DSN" up

goose-one:
	goose -dir internal/storage/postgres/migrations postgres "$$DATABASE_DSN" up-by-one

goose-down:
	goose -dir internal/storage/postgres/migrations postgres "$$DATABASE_DSN" down
