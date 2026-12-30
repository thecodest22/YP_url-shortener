package file

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

func TestLegacyAliasesAndBatchDuplicates(t *testing.T) {
	cfg := Config{Path: filepath.Join(t.TempDir(), "urls.json")}
	const legacy = `{"id":1,"short_url":"a","original_url":"https://example.org"}
{"id":2,"short_url":"b","original_url":"https://example.org"}
`
	require.NoError(t, os.WriteFile(cfg.Path, []byte(legacy), 0600))
	s, err := New(cfg)
	require.NoError(t, err)
	items := []storage.BatchItem{
		{ShortID: "c", OriginalURL: "https://example.org"},
		{ShortID: "d", OriginalURL: "https://example.net"},
		{ShortID: "e", OriginalURL: "https://example.net"},
	}
	saved, err := s.WriteBatch(t.Context(), items)
	require.NoError(t, err)
	assert.Equal(t, storage.WriteResult{ShortID: "a"}, saved["https://example.org"])
	assert.Equal(t, storage.WriteResult{ShortID: "d", Created: true}, saved["https://example.net"])
	reopened, err := New(cfg)
	require.NoError(t, err)
	got, err := reopened.Read(t.Context(), "b")
	require.NoError(t, err)
	assert.Equal(t, "https://example.org", got)
	result, err := reopened.Write(t.Context(), "f", "https://example.net")
	require.NoError(t, err)
	assert.Equal(t, storage.WriteResult{ShortID: "d"}, result)
	data, err := os.ReadFile(cfg.Path)
	require.NoError(t, err)
	assert.Equal(t, legacy+`{"id":3,"short_url":"d","original_url":"https://example.net"}`+"\n", string(data))
}

func TestStorage_WriteBatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	st, err := New(Config{Path: path})
	require.NoError(t, err)

	items := []storage.BatchItem{
		{ShortID: "first", OriginalURL: "https://example.com/1"},
		{ShortID: "second", OriginalURL: "https://example.com/2"},
	}
	_, err = st.WriteBatch(t.Context(), items)
	require.NoError(t, err)

	first, err := st.Read(t.Context(), "first")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/1", first)
	second, err := st.Read(t.Context(), "second")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/2", second)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t,
		"{\"id\":1,\"short_url\":\"first\",\"original_url\":\"https://example.com/1\"}\n"+
			"{\"id\":2,\"short_url\":\"second\",\"original_url\":\"https://example.com/2\"}\n",
		string(data),
	)
}

func TestStorage_WriteBatchDoesNotPartiallyApplyConflict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	st, err := New(Config{Path: path})
	require.NoError(t, err)
	_, err = st.Write(t.Context(), "existing", "https://example.com/existing")
	require.NoError(t, err)

	_, err = st.WriteBatch(t.Context(), []storage.BatchItem{
		{ShortID: "new", OriginalURL: "https://example.com/new"},
		{ShortID: "existing", OriginalURL: "https://example.com/replacement"},
	})
	require.ErrorIs(t, err, storage.ErrAlreadyExists)

	_, err = st.Read(t.Context(), "new")
	assert.ErrorIs(t, err, storage.ErrNotExists)
	got, err := st.Read(t.Context(), "existing")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/existing", got)
}
