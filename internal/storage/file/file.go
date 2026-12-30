package file

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
	"github.com/thecodest22/YP_url-shortener/internal/storage/memory"
)

type record struct {
	ID          int    `json:"id"` // Не является PK. Просто требуется по ТЗ, видать, чтоб было интереснее.
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

// Storage хранит ссылки в JSON-файле и поддерживает индекс для чтения из памяти.
type Storage struct {
	path   string
	memory *memory.Storage
	lastID int
}

// New восстанавливает ссылки из файла. Отсутствующий или пустой файл означает пустое хранилище.
// В случае обрыва дозаписи в файл незавершенная последняя запись при чтении обрезается и не мешает восстановлению.
func New(cfg Config) (*Storage, error) {
	// Валидируем конфиг. Если передан пустой путь, кидаем ошибку.
	if cfg.Path == "" {
		return nil, errors.New("empty file storage path")
	}

	s := &Storage{
		path:   cfg.Path,
		memory: memory.New(),
	}

	data, err := os.ReadFile(cfg.Path)

	// Если файла не существует, возвращаем хранилище с пустым индексом.
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}

	// Если произошла другая ошибка, возвращаем ее, нужно дебажить причину.
	if err != nil {
		return nil, fmt.Errorf("read URL storage: %w", err)
	}

	// Считаем, сколько байт файла относится к завершенным записям.
	// Запись считается завершенной, только если строка заканчивается переводом строки,
	// т.к. json.Encoder.Encode пишет JSON и "\n" одним вызовом Write.
	// Обрыв записи (кончилось место на диске, процесс убили посередине) оставляет хвост без завершающего "\n".
	// Такой хвост отбрасываем, чтобы следующая дозапись не склеилась с битой строкой и не испортила уже следующую запись.
	valid := len(data)
	if valid > 0 && data[valid-1] != '\n' {
		valid = bytes.LastIndexByte(data, '\n') + 1
	}

	for _, line := range bytes.Split(data[:valid], []byte{'\n'}) {
		// Пустые строки пропускаем: данных они не несут.
		if len(line) == 0 {
			continue
		}

		var rec record
		if err := json.Unmarshal(line, &rec); err != nil {
			// Завершенная запись, которая не разбирается, - это повреждение данных, а не обрыв дозаписи.
			return nil, fmt.Errorf("decode URL storage record: %w", err)
		}

		if err := s.memory.Restore(rec.ShortURL, rec.OriginalURL); err != nil {
			return nil, fmt.Errorf("restore URL storage index: %w", err)
		}
		s.lastID = max(s.lastID, rec.ID)
	}

	// Обрезаем файл до границы последней завершенной записи, если хвост отбросили.
	if valid < len(data) {
		if err := os.Truncate(cfg.Path, int64(valid)); err != nil {
			return nil, fmt.Errorf("truncate URL storage: %w", err)
		}
	}

	return s, nil
}

// Read возвращает исходный URL по короткому идентификатору.
func (s *Storage) Read(ctx context.Context, shortID string) (string, error) {
	return s.memory.Read(ctx, shortID)
}

// Write сохраняет новую ссылку, не перезаписывая существующий ключ.
func (s *Storage) Write(ctx context.Context, shortID, originalURL string) (storage.WriteResult, error) {
	results, err := s.WriteBatch(ctx, []storage.BatchItem{{ShortID: shortID, OriginalURL: originalURL}})
	return results[originalURL], err
}

// WriteBatch дописывает только новые ссылки в JSON Lines-файл.
func (s *Storage) WriteBatch(ctx context.Context, items []storage.BatchItem) (map[string]storage.WriteResult, error) {
	// Проверка ключей, нумерация и обновление индексов идут под одной блокировкой.
	// Иначе две горутины могут вычислить одинаковые ID. Индекс меняем только после записи в файл.
	// Функция дозаписи в persist-хранилище идет по элементам, создает значения записей и вызывает дозапись в файл.
	return s.memory.WriteBatchWith(ctx, items, func(fresh []storage.BatchItem) error {
		records := make([]record, len(fresh))
		for i, item := range fresh {
			records[i] = record{ID: s.lastID + i + 1, ShortURL: item.ShortID, OriginalURL: item.OriginalURL}
		}
		if err := appendRecords(s.path, records); err != nil {
			return fmt.Errorf("save URL storage batch: %w", err)
		}
		s.lastID += len(fresh)
		return nil
	})
}

// appendRecords добавляет JSON Lines-записи в конец файла.
func appendRecords(path string, records []record) error {
	// Будем накапливать сериализованные данные в буфер, а потом запишем одной операцией.
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)

	for _, rec := range records {
		if err := encoder.Encode(rec); err != nil {
			return err
		}
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}

	// Записываем сразу все данные из буфера.
	// Перестраховываемся и дополнительно сверяем количество записанных данных с количеством переданных.
	n, err := f.Write(data.Bytes())
	if err == nil && n != data.Len() {
		err = io.ErrShortWrite
	}
	if err != nil {
		_ = f.Close()
		return err
	}

	// Close не просто освобождает дескриптор: часть ошибок записи (например, "нет места на диске") может всплыть
	// именно при закрытии, поэтому возвращаем результат, иначе не узнаем о неудачной записи.
	return f.Close()
}
