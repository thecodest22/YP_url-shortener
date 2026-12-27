package postgres

import (
	"io/fs"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigrationsAreReadFromDirectory(t *testing.T) {
	migrationFS := os.DirFS("migrations")
	data, err := fs.ReadFile(migrationFS, "00001_create_urls.sql")
	require.NoError(t, err)
	content := string(data)
	require.Contains(t, content, "-- +goose Up")
	require.Contains(t, content, "-- +goose Down")
}
