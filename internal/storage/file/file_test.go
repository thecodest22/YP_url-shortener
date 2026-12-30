package file

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

func TestStorage_Restart(t *testing.T) {
	cfg := Config{Path: filepath.Join(t.TempDir(), "urls.json")}
	s, err := New(cfg)
	require.NoError(t, err)
	_, err = s.Write(t.Context(), "first", "https://example.com/1")
	require.NoError(t, err)

	// Имитируем перезапуск: у нового экземпляра нет доступа к прежнему индексу.
	reopened, err := New(cfg)
	require.NoError(t, err)
	url, err := reopened.Read(t.Context(), "first")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/1", url)

	_, err = reopened.Write(t.Context(), "first", "https://example.com/other")
	require.ErrorIs(t, err, storage.ErrAlreadyExists)
	_, err = reopened.Write(t.Context(), "second", "https://example.com/2")
	require.NoError(t, err)

	data, err := os.ReadFile(cfg.Path)
	require.NoError(t, err)
	assert.Equal(t, "{\"id\":1,\"short_url\":\"first\",\"original_url\":\"https://example.com/1\"}\n{\"id\":2,\"short_url\":\"second\",\"original_url\":\"https://example.com/2\"}\n", string(data))
}

func TestNew(t *testing.T) {
	t.Run("empty file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "urls.json")
		require.NoError(t, os.WriteFile(path, nil, 0600))
		s, err := New(Config{Path: path})
		require.NoError(t, err)
		_, err = s.Read(t.Context(), "missing")
		assert.ErrorIs(t, err, storage.ErrNotExists)
	})

	t.Run("unterminated last record is truncated", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "urls.json")
		// Первая запись завершена, вторая оборвана на середине (эмуляция обрыва дозаписи).
		data := "{\"id\":1,\"short_url\":\"first\",\"original_url\":\"https://example.com/1\"}\n{\"id\":2,\"short_url\":\"second\",\"orig"
		require.NoError(t, os.WriteFile(path, []byte(data), 0600))

		s, err := New(Config{Path: path})
		require.NoError(t, err)

		// Валидная запись восстановлена, оборванная - отброшена.
		url, err := s.Read(t.Context(), "first")
		require.NoError(t, err)
		assert.Equal(t, "https://example.com/1", url)
		_, err = s.Read(t.Context(), "second")
		assert.ErrorIs(t, err, storage.ErrNotExists)

		// Файл обрезан до последней завершенной записи.
		trimmed, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, data[:bytes.IndexByte([]byte(data), '\n')+1], string(trimmed))

		// Новая запись не склеивается с обрезанным хвостом.
		_, err = s.Write(t.Context(), "third", "https://example.com/3")
		require.NoError(t, err)
		rewritten, err := os.ReadFile(path)
		require.NoError(t, err)
		lines := bytes.Split(bytes.TrimSpace(rewritten), []byte("\n"))
		require.Len(t, lines, 2)
	})

	t.Run("unterminated single record becomes empty storage", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "urls.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"id":`), 0600))
		s, err := New(Config{Path: path})
		require.NoError(t, err)
		_, err = s.Read(t.Context(), "missing")
		assert.ErrorIs(t, err, storage.ErrNotExists)
	})

	t.Run("complete but invalid JSON line is fatal", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "urls.json")
		// Завершенная (с \n), но не разбираемая строка - повреждение данных, а не обрыв дописи.
		require.NoError(t, os.WriteFile(path, []byte("not a json\n"), 0600))
		_, err := New(Config{Path: path})
		assert.Error(t, err)
	})

	t.Run("empty path", func(t *testing.T) {
		_, err := New(Config{})
		assert.Error(t, err)
	})
}

func TestStorage_FailedWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	s, err := New(Config{Path: path})
	require.NoError(t, err)

	// Каталог на месте файла гарантирует ошибку открытия на запись независимо от прав пользователя.
	require.NoError(t, os.Mkdir(path, 0700))
	_, err = s.Write(t.Context(), "key", "https://example.com/failed")
	require.Error(t, err)
	_, err = s.Read(t.Context(), "key")
	assert.ErrorIs(t, err, storage.ErrNotExists)

	require.NoError(t, os.Remove(path))
	_, err = s.Write(t.Context(), "key", "https://example.com/retry")
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "{\"id\":1,\"short_url\":\"key\",\"original_url\":\"https://example.com/retry\"}\n", string(data))
}

func TestStorage_ConcurrentWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	s, err := New(Config{Path: path})
	require.NoError(t, err)

	const count = 8
	var wg sync.WaitGroup
	for i := range count {
		wg.Go(func() {
			key := fmt.Sprintf("key%d", i)
			_, err := s.Write(t.Context(), key, "https://example.com/"+key)
			assert.NoError(t, err)
		})
	}
	wg.Wait()

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var records []record
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		var rec record
		require.NoError(t, json.Unmarshal(line, &rec))
		records = append(records, rec)
	}
	require.Len(t, records, count)
	// Порядок горутин неизвестен, но номера записей должны идти подряд.
	for i, rec := range records {
		assert.Equal(t, i+1, rec.ID)
	}
}
