package file

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	mu      sync.RWMutex
	path    string
	memory  *memory.Storage
	records []record
	lastID  int
}

// New восстанавливает ссылки из файла. Отсутствующий или пустой файл означает пустое хранилище.
func New(cfg Config) (*Storage, error) {
	// Валидируем конфиг. Если передан пустой путь, кидаем ошибку.
	if cfg.Path == "" {
		return nil, errors.New("empty file storage path")
	}

	s := &Storage{
		path:   cfg.Path,
		memory: memory.New(),
	}

	// Читаем данные из файла. Под капотом - открытие файла в режиме O_RDONLY и закрытие через defer,
	// поэтому тут никаких доп действий не нужно. В файле - массив JSON-объектов, поэтому построчное чтение
	// с помощью, например, bufio, как в уроке, нам ничего не даст.
	data, err := os.ReadFile(cfg.Path)

	// Если файла не существует, возвращаем хранилище с nil-слайсом данных и пустым индексом.
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}

	// Если произошла другая ошибка, возвращаем ее, нужно дебажить причину.
	if err != nil {
		return nil, fmt.Errorf("read URL storage: %w", err)
	}

	// Если файл прочитан, но он пустой, тоже возвращаем пустое хранилище (как при несуществующем файле).
	if len(bytes.TrimSpace(data)) == 0 {
		return s, nil
	}

	// Пытаемся анмаршаллить данные файла, возвращаем ошибку, если данные нечитаемы или имеют не ту структуру.
	if err := json.Unmarshal(data, &s.records); err != nil {
		return nil, fmt.Errorf("decode URL storage: %w", err)
	}

	// Заполняем индекс нашего хранилища и одновременно находим максимальный ID.
	for _, rec := range s.records {
		if err := s.memory.Write(context.Background(), rec.ShortURL, rec.OriginalURL); err != nil {
			return nil, fmt.Errorf("restore URL storage index: %w", err)
		}
		s.lastID = max(s.lastID, rec.ID)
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

	// Добавляем запись не сразу в s.records, а во временную переменную. Переприсвоим только при успешной записи.
	records := append(s.records, record{
		ID:          s.lastID + 1,
		ShortURL:    key,
		OriginalURL: val,
	})

	// Сохраняем все записи целиком.
	if err := save(s.path, records); err != nil {
		return fmt.Errorf("save URL storage: %w", err)
	}

	// Если запись удалась, сохраняем также в рантайм-хранилище.
	if err := s.memory.Write(ctx, key, val); err != nil {
		return fmt.Errorf("update URL storage index: %w", err)
	}

	// Делаем ссылку доступной для чтения только после успешной записи в файл и в рантайм-хранилище.
	s.records = records
	s.lastID++
	return nil
}

// save заменяет файл целиком, чтобы при ошибке записи сохранить предыдущую версию.
func save(path string, records []record) error {
	// Создаем временный файл и будем писать в него. В случае успешной записи переименуем его как постоянный файл.
	// А в случае ошибки у нас сохранится предыдущая версия файла.
	f, err := os.CreateTemp(filepath.Dir(path), ".urls-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())

	if err := json.NewEncoder(f).Encode(records); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
