package file

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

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
	mu     sync.RWMutex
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

		if err := s.memory.Write(context.Background(), rec.ShortURL, rec.OriginalURL); err != nil {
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
func (s *Storage) Read(ctx context.Context, key string) (string, error) {
	return s.memory.Read(ctx, key)
}

// Write сохраняет новую ссылку, не перезаписывая существующий ключ.
func (s *Storage) Write(ctx context.Context, key, val string) error {
	// Объявляем лок строго ДО начала чтения или записи. Иначе две горутины вычислят одинаковый ID для записей.
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.memory.Read(ctx, key); err == nil {
		return storage.ErrAlreadyExists
	} else if !errors.Is(err, storage.ErrNotExists) {
		return fmt.Errorf("check URL storage: %w", err)
	}

	rec := record{
		ID:          s.lastID + 1,
		ShortURL:    key,
		OriginalURL: val,
	}

	// Добавляем одну JSON Lines-запись в конец файла.
	if err := appendRecords(s.path, []record{rec}); err != nil {
		return fmt.Errorf("save URL storage: %w", err)
	}

	// Если запись удалась, сохраняем также в рантайм-хранилище.
	if err := s.memory.Write(ctx, key, val); err != nil {
		return fmt.Errorf("update URL storage index: %w", err)
	}

	// Делаем ссылку доступной для чтения только после успешной записи в файл и в рантайм-хранилище.
	s.lastID++
	return nil
}

// WriteBatch атомарно дописывает пакет новых ссылок в JSON Lines-файл.
func (s *Storage) WriteBatch(ctx context.Context, items []storage.BatchItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	itemsLen := len(items)

	// Проверяем уникальность ID в memory-хранилище и среди текущего батча.
	keys := make(map[string]struct{}, itemsLen)
	records := make([]record, 0, itemsLen)
	for i, item := range items {
		// Вызываем чтение из memory-хранилища. Если ID уже существует - сразу отдаем ошибку,
		// нужно перегенерить ID для всей пачки. Также ловим другие ошибки, кроме ErrNotExists (это как раз хорошо).
		if _, err := s.memory.Read(ctx, item.Key); err == nil {
			return storage.ErrAlreadyExists
		} else if !errors.Is(err, storage.ErrNotExists) {
			return fmt.Errorf("check URL storage item %d: %w", i, err)
		}
		if _, exists := keys[item.Key]; exists {
			return storage.ErrAlreadyExists
		}
		keys[item.Key] = struct{}{}
		records = append(records, record{ID: s.lastID + i + 1, ShortURL: item.Key, OriginalURL: item.Value})
	}

	// Сохраняем записи в файл.
	if err := appendRecords(s.path, records); err != nil {
		return fmt.Errorf("save URL storage batch: %w", err)
	}

	// Если удачно сохранили в файл, обновляем memory-хранилище. При записи тоже могут быть ошибки,
	// но источник правды у нас файл, а мы его уже сохранили.
	for _, item := range items {
		if err := s.memory.Write(ctx, item.Key, item.Value); err != nil {
			return fmt.Errorf("update URL storage index: %w", err)
		}
	}
	s.lastID += itemsLen

	return nil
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
