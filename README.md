# Сервис сокращения URL

Учебный сервис (Яндекс Практикум) для сокращения ссылки:

- `POST /` — принимает URL в теле запроса, возвращает сокращенный в виде `201 Created`;
- `POST /api/shorten` — принимает JSON `{"url": "..."}`, возвращает JSON `{"result": "..."}`;
- `GET /{id}` — возвращает исходный URL по сокращенному идентификатору (`307 Temporary Redirect`);
- `GET /healthz` — проверка работоспособности.

Ссылки хранятся в памяти и дублируются в файл в формате [JSON Lines](https://jsonlines.org/):
каждая запись — отдельная строка с JSON-объектом. При перезапуске сервис восстанавливает
данные из файла.

## Запуск

Требуется Go из `go.mod` (в проекте указан `go 1.27`).

```sh
go run ./cmd/shortener
```

С флагами:

```sh
go run ./cmd/shortener -a localhost:8080 -b http://localhost:8080 -f urls.json
```

С файлом конфигурации:

```sh
go run ./cmd/shortener -c config.yaml
```

## Конфигурация

Значения собираются из четырех источников. Приоритет по возрастанию:

1. значения по умолчанию в коде;
2. YAML-файл конфигурации (`-c`/`--config`);
3. флаги командной строки;
4. переменные окружения.

### Флаги

| Флаг | Короткий | Значение по умолчанию | Назначение |
| --- | --- | --- | --- |
| `--server-address` | `-a` | `localhost:8080` | адрес для приема HTTP-запросов |
| `--base-url` | `-b` | `http://localhost:8080` | базовый URL сокращенных ссылок в ответах |
| `--log-level` | `-l` | `INFO` | уровень логирования (`DEBUG`, `INFO`, `WARN`, `ERROR`) |
| `--log-format` | | `text` | формат логов: `text` или `json` |
| `--file-storage-path` | `-f` | `urls.json` | путь к файлу хранения ссылок |
| `--config` | `-c` | | путь к YAML-файлу конфигурации |

### Переменные окружения

| Переменная | Соответствие |
| --- | --- |
| `SERVER_ADDRESS` | `server.address` |
| `BASE_URL` | `handler.base_url` |
| `LOG_LEVEL` | `logger.level` |
| `LOG_FORMAT` | `logger.format` |
| `FILE_STORAGE_PATH` | `file_storage.path` |

### Файл конфигурации

Пример — [`config.example.yaml`](config.example.yaml). Он содержит все поддерживаемые
параметры со значениями по умолчанию, его можно скопировать и использовать как основу:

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