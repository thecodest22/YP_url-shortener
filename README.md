# Сервис сокращения URL

Учебный сервис сокращения ссылок (Яндекс Практикум).

## HTTP API

- `POST /` — принимает URL в теле запроса, возвращает `201 Created` и короткую ссылку;
- `POST /api/shorten` — принимает JSON `{"url": "..."}`, возвращает JSON `{"result": "..."}`;
- `GET /{id}` — возвращает исходный URL по сокращенному идентификатору (`307 Temporary Redirect`);
- `GET /healthz` — возвращает `200 OK`, если HTTP-сервис отвечает. Подключение к БД не проверяет;
- `GET /ping` — проверяет соединение с PostgreSQL. Возвращает `200 OK` при успехе и `500 Internal Server Error`, если БД не настроена, проверка завершилась ошибкой или истек таймаут в 3 секунды.

Ссылки хранятся в памяти и дублируются в файл в формате [JSON Lines](https://jsonlines.org/):
каждая запись — отдельная строка с JSON-объектом. При перезапуске сервис восстанавливает
данные из файла. PostgreSQL пока используется только для проверки соединения.

## Запуск

Требуется Go 1.27 (см. [go.mod](go.mod)). Для сокращения ссылок достаточно запустить сервис без БД:

```sh
go run ./cmd/shortener
```

Чтобы включить проверку соединения, укажите строку подключения (DSN) к PostgreSQL 10 или новее.
Если драйвер не может разобрать DSN, сервис завершится с ошибкой при запуске.
Доступность БД проверяется только при запросе `GET /ping`.

### Локально с Docker Compose и Make

В корне проекта создайте файл локальных настроек из шаблона:

```sh
cp deploy/example.env deploy/.env
```

В `deploy/.env` задайте `PG_USER`, `PG_PASS` и `PG_DB` для инициализации PostgreSQL.
`PG_PORT` задает порт на хосте (по умолчанию `5432`). В `DATABASE_DSN` укажите те же
имя пользователя, пароль и базу данных, а в качестве адреса — `localhost` и порт `PG_PORT`.

Запустите PostgreSQL в контейнере, а затем сервис на хосте:

```sh
docker compose -f deploy/docker-compose.yml up -d postgres
make run
```

`make run` загружает переменные из `deploy/.env`. Проверьте подключение из другого терминала:

```sh
curl -i http://localhost:8080/ping
```

### Запуск напрямую

`go run` не загружает `deploy/.env` автоматически. Для подключения к БД задайте `DATABASE_DSN`
в окружении процесса или передайте строку подключения через `-d`, заменив значения в примере своими:

```sh
go run ./cmd/shortener -d 'postgres://USER:PASSWORD@localhost:5432/DB_NAME?sslmode=disable'
```

## Конфигурация

Значения собираются из четырех источников. Приоритет по возрастанию:

1. значения по умолчанию в коде;
2. YAML-файл конфигурации (`-c`/`--config`);
3. флаги командной строки;
4. переменные окружения.

Если DSN отсутствует или пуст, сервис запускается без PostgreSQL. DSN читается только из `DATABASE_DSN`
или `-d` (`--database-dsn`). Если заданы оба источника, приоритет у `DATABASE_DSN`.

### Флаги

| Флаг | Короткий | Значение по умолчанию | Назначение |
| --- | --- | --- | --- |
| `--server-address` | `-a` | `localhost:8080` | адрес для приема HTTP-запросов |
| `--base-url` | `-b` | `http://localhost:8080` | базовый URL сокращенных ссылок в ответах |
| `--log-level` | `-l` | `INFO` | уровень логирования (`DEBUG`, `INFO`, `WARN`, `ERROR`) |
| `--log-format` | | `text` | формат логов: `text` или `json` |
| `--file-storage-path` | `-f` | `urls.json` | путь к файлу хранения ссылок |
| `--database-dsn` | `-d` | нет | строка подключения к PostgreSQL |
| `--config` | `-c` | | путь к YAML-файлу конфигурации |

### Переменные окружения

| Переменная | Поле YAML |
| --- | --- |
| `SERVER_ADDRESS` | `server.address` |
| `BASE_URL` | `handler.base_url` |
| `LOG_LEVEL` | `logger.level` |
| `LOG_FORMAT` | `logger.format` |
| `FILE_STORAGE_PATH` | `file_storage.path` |
| `DATABASE_DSN` | не читается из YAML |

### Файл конфигурации

[`config.example.yaml`](config.example.yaml) содержит все доступные в YAML параметры
со значениями по умолчанию. Пример запуска с `DATABASE_DSN` в окружении:

```sh
cp config.example.yaml config.yaml
go run ./cmd/shortener -c config.yaml
```

```yaml
server:
  address: "localhost:8080"

logger:
  level: "INFO"
  format: "text"

handler:
  base_url: "http://localhost:8080"

file_storage:
  path: "urls.json"
```

## Формат файла хранения

Файл (по умолчанию `urls.json`) хранит по одной записи на строку в формате JSON Lines:

```json
{"id":1,"short_url":"abc123","original_url":"https://example.com"}
{"id":2,"short_url":"def456","original_url":"https://another.example/page"}
```

Новые записи добавляются дописыванием в конец файла, при старте файл читается построчно
и используется для восстановления индекса в памяти.

## Запуск автотестов

Для успешного запуска автотестов называйте ветки `iter<number>`, где `<number>` — порядковый номер инкремента. Например, в ветке с названием `iter4` запустятся автотесты для инкрементов с первого по четвертый.

При мерже ветки с инкрементом в основную ветку `main` будут запускаться все автотесты.

Подробнее про локальный и автоматический запуск читайте в [README автотестов](https://github.com/Yandex-Practicum/go-autotests).
