package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

type mockBatchStorage struct {
	batchCalls int
	batchErrs  []error
	items      []storage.BatchItem
}

func (s *mockBatchStorage) Read(context.Context, string) (string, error) {
	return "", storage.ErrNotExists
}

func (s *mockBatchStorage) Write(context.Context, string, string) error {
	return nil
}

func (s *mockBatchStorage) WriteBatch(_ context.Context, items []storage.BatchItem) error {
	call := s.batchCalls
	s.batchCalls++
	if call < len(s.batchErrs) && s.batchErrs[call] != nil {
		return s.batchErrs[call]
	}
	s.items = append([]storage.BatchItem(nil), items...)
	return nil
}

func TestShortenBatch(t *testing.T) {
	storageMock := &mockBatchStorage{}
	svc := NewURLShortener(storageMock)

	ids, err := svc.ShortenBatch(t.Context(), []string{
		"https://example.com/one",
		"https://example.com/two",
	})

	require.NoError(t, err)
	require.Len(t, ids, 2)
	assert.Len(t, storageMock.items, 2)
	assert.Equal(t, ids[0], storageMock.items[0].Key)
	assert.Equal(t, ids[1], storageMock.items[1].Key)
	assert.Equal(t, "https://example.com/one", storageMock.items[0].Value)
	assert.Equal(t, "https://example.com/two", storageMock.items[1].Value)
}

func TestShortenBatchValidationHappensBeforeWrite(t *testing.T) {
	storageMock := &mockBatchStorage{}
	svc := NewURLShortener(storageMock)

	_, err := svc.ShortenBatch(t.Context(), []string{
		"https://example.com/valid",
		"not a URL",
		"also not a URL",
	})

	require.Error(t, err)
	assert.Equal(t, 0, storageMock.batchCalls)
	assert.Contains(t, err.Error(), "item 1")
	assert.Contains(t, err.Error(), "item 2")
}

func TestShortenBatchRetriesIDConflict(t *testing.T) {
	storageMock := &mockBatchStorage{batchErrs: []error{storage.ErrAlreadyExists, nil}}
	svc := NewURLShortener(storageMock)

	ids, err := svc.ShortenBatch(t.Context(), []string{"https://example.com"})

	require.NoError(t, err)
	assert.Len(t, ids, 1)
	assert.Equal(t, 2, storageMock.batchCalls)
}

func TestShortenBatchReturnsStorageError(t *testing.T) {
	storageMock := &mockBatchStorage{batchErrs: []error{errors.New("database unavailable")}}
	svc := NewURLShortener(storageMock)

	_, err := svc.ShortenBatch(t.Context(), []string{"https://example.com"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "database unavailable")
}
