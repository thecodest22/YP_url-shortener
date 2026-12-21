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
	require.NoError(t, s.Write(t.Context(), "first", "https://example.com/1"))

	// Имитируем перезапуск: у нового экземпляра нет доступа к прежнему индексу.
	reopened, err := New(cfg)
	require.NoError(t, err)
	url, err := reopened.Read(t.Context(), "first")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/1", url)

	err = reopened.Write(t.Context(), "first", "https://example.com/other")
	require.ErrorIs(t, err, storage.ErrAlreadyExists)
	require.NoError(t, reopened.Write(t.Context(), "second", "https://example.com/2"))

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

	t.Run("invalid JSON", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "urls.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"id":`), 0600))
		_, err := New(Config{Path: path})
		var syntaxErr *json.SyntaxError
		assert.ErrorAs(t, err, &syntaxErr)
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

	// Каталог на месте файла гарантирует ошибку переименования независимо от прав пользователя.
	require.NoError(t, os.Mkdir(path, 0700))
	require.Error(t, s.Write(t.Context(), "key", "https://example.com/failed"))
	_, err = s.Read(t.Context(), "key")
	assert.ErrorIs(t, err, storage.ErrNotExists)

	require.NoError(t, os.Remove(path))
	require.NoError(t, s.Write(t.Context(), "key", "https://example.com/retry"))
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
			assert.NoError(t, s.Write(t.Context(), key, "https://example.com/"+key))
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
