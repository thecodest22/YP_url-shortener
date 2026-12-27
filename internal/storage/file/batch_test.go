package file

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

func TestStorage_WriteBatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	st, err := New(Config{Path: path})
	require.NoError(t, err)

	items := []storage.BatchItem{
		{Key: "first", Value: "https://example.com/1"},
		{Key: "second", Value: "https://example.com/2"},
	}
	require.NoError(t, st.WriteBatch(t.Context(), items))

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
	require.NoError(t, st.Write(t.Context(), "existing", "https://example.com/existing"))

	err = st.WriteBatch(t.Context(), []storage.BatchItem{
		{Key: "new", Value: "https://example.com/new"},
		{Key: "existing", Value: "https://example.com/replacement"},
	})
	require.ErrorIs(t, err, storage.ErrAlreadyExists)

	_, err = st.Read(t.Context(), "new")
	assert.ErrorIs(t, err, storage.ErrNotExists)
	got, err := st.Read(t.Context(), "existing")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/existing", got)
}
