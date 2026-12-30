package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thecodest22/YP_url-shortener/internal/config"
	"github.com/thecodest22/YP_url-shortener/internal/storage"
	"github.com/thecodest22/YP_url-shortener/internal/storage/file"
)

func TestNewStorageFallsBackToMemory(t *testing.T) {
	resources, err := newStorage(t.Context(), config.Config{})
	require.NoError(t, err)
	defer resources.close()

	require.NotNil(t, resources.storage)
	assert.Nil(t, resources.pinger)
	_, err = resources.storage.Write(t.Context(), "key", "https://example.com")
	require.NoError(t, err)

	got, err := resources.storage.Read(t.Context(), "key")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com", got)
}

func TestNewStorageFallsBackToFile(t *testing.T) {
	path := t.TempDir() + "/urls.json"
	resources, err := newStorage(t.Context(), config.Config{
		FileStorage: file.Config{Path: path},
	})
	require.NoError(t, err)
	defer resources.close()

	assert.Nil(t, resources.pinger)
	_, err = resources.storage.Write(t.Context(), "key", "https://example.com")
	require.NoError(t, err)

	got, err := resources.storage.Read(t.Context(), "key")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com", got)
	_, err = resources.storage.Read(t.Context(), "missing")
	assert.ErrorIs(t, err, storage.ErrNotExists)
}
