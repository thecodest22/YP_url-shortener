package memory

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

func TestConcurrentOriginalURL(t *testing.T) {
	st := New()
	const original = "https://example.org"
	const count = 20
	results := make(chan storage.WriteResult, count)
	for i := range count {
		go func() {
			shortID := fmt.Sprint(i)
			if i%2 == 0 {
				result, err := st.Write(t.Context(), shortID, original)
				assert.NoError(t, err)
				results <- result
				return
			}
			saved, err := st.WriteBatch(t.Context(), []storage.BatchItem{{ShortID: shortID, OriginalURL: original}})
			assert.NoError(t, err)
			results <- saved[original]
		}()
	}
	created := 0
	var shortID string
	for i := range count {
		result := <-results
		if i == 0 {
			shortID = result.ShortID
		}
		assert.Equal(t, shortID, result.ShortID)
		if result.Created {
			created++
		}
	}
	assert.Equal(t, 1, created)
}

func TestStorage_WriteBatch(t *testing.T) {
	tests := []struct {
		name    string
		initial map[string]string
		items   []storage.BatchItem
		wantErr error
	}{
		{
			name: "writes all items",
			items: []storage.BatchItem{
				{ShortID: "first", OriginalURL: "https://example.com/1"},
				{ShortID: "second", OriginalURL: "https://example.com/2"},
			},
		},
		{
			name:    "rejects key already in storage",
			initial: map[string]string{"first": "https://example.com/old"},
			items:   []storage.BatchItem{{ShortID: "first", OriginalURL: "https://example.com/new"}},
			wantErr: storage.ErrAlreadyExists,
		},
		{
			name: "rejects duplicate key inside batch",
			items: []storage.BatchItem{
				{ShortID: "first", OriginalURL: "https://example.com/1"},
				{ShortID: "first", OriginalURL: "https://example.com/2"},
			},
			wantErr: storage.ErrAlreadyExists,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			st := New()
			for shortID, originalURL := range test.initial {
				st.urls[shortID] = originalURL
			}

			_, err := st.WriteBatch(t.Context(), test.items)
			if test.wantErr != nil {
				assert.ErrorIs(t, err, test.wantErr)
				assert.Equal(t, len(test.initial), len(st.urls))
				for shortID, originalURL := range test.initial {
					assert.Equal(t, originalURL, st.urls[shortID])
				}
				return
			}

			require.NoError(t, err)
			assert.Equal(t, map[string]string{
				"first":  "https://example.com/1",
				"second": "https://example.com/2",
			}, st.urls)
		})
	}
}
