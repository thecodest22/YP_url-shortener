package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
	"github.com/thecodest22/YP_url-shortener/internal/storage/memory"
)

type mockBatchStorage struct {
	mockURLStorage
	batchCalls int
	batchErrs  []error
	items      []storage.BatchItem
}

func (s *mockBatchStorage) WriteBatch(_ context.Context, items []storage.BatchItem) (map[string]storage.WriteResult, error) {
	call := s.batchCalls
	s.batchCalls++
	if call < len(s.batchErrs) && s.batchErrs[call] != nil {
		return nil, s.batchErrs[call]
	}
	s.items = append([]storage.BatchItem(nil), items...)
	result := make(map[string]storage.WriteResult)
	for _, item := range items {
		result[item.OriginalURL] = storage.WriteResult{ShortID: item.ShortID, Created: true}
	}
	return result, nil
}

func TestShortenBatch(t *testing.T) {
	storageMock := &mockBatchStorage{}
	svc := NewURLShortener(storageMock)

	results, err := svc.ShortenBatch(t.Context(), []string{
		"https://example.com/one",
		"https://example.com/two",
	})

	require.NoError(t, err)
	require.Len(t, results, 2)
	require.Len(t, storageMock.items, 2)
	assert.Equal(t, storageMock.items[0].ShortID, results[0].ShortID)
	assert.Equal(t, storageMock.items[1].ShortID, results[1].ShortID)
	assert.Equal(t, "https://example.com/one", storageMock.items[0].OriginalURL)
	assert.Equal(t, "https://example.com/two", storageMock.items[1].OriginalURL)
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

	results, err := svc.ShortenBatch(t.Context(), []string{"https://example.com"})

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.True(t, results[0].Created)
	assert.Equal(t, 2, storageMock.batchCalls)
}

func TestShortenBatchUsesStoredIDsForDuplicates(t *testing.T) {
	storageMock := &mockBatchStorage{}
	svc := NewURLShortener(storageMock)

	results, err := svc.ShortenBatch(t.Context(), []string{
		"https://example.com",
		"https://example.com",
		"https://other.example",
	})

	require.NoError(t, err)
	require.Len(t, results, 3)
	assert.Equal(t, results[0], results[1])
	assert.NotEqual(t, results[0].ShortID, results[2].ShortID)
	require.Len(t, storageMock.items, 3)
	assert.Equal(t, storageMock.items[1].ShortID, results[0].ShortID)
}

func TestShortenBatchCreatedPerOriginalURL(t *testing.T) {
	svc := NewURLShortener(memory.New())
	const existing = "https://example.org/old"
	const fresh = "https://example.org/new"
	first, err := svc.Shorten(t.Context(), existing)
	require.NoError(t, err)

	results, err := svc.ShortenBatch(t.Context(), []string{fresh, existing, fresh})
	require.NoError(t, err)
	require.Len(t, results, 3)
	assert.True(t, results[0].Created)
	assert.Equal(t, ShortenResult{ShortID: first.ShortID, Created: false}, results[1])
	assert.Equal(t, results[0], results[2])
}

func TestShortenBatchReturnsStorageError(t *testing.T) {
	storageMock := &mockBatchStorage{batchErrs: []error{errors.New("database unavailable")}}
	svc := NewURLShortener(storageMock)

	_, err := svc.ShortenBatch(t.Context(), []string{"https://example.com"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "database unavailable")
}
