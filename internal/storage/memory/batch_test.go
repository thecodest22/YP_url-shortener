package memory

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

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
				{Key: "first", Value: "https://example.com/1"},
				{Key: "second", Value: "https://example.com/2"},
			},
		},
		{
			name:    "rejects key already in storage",
			initial: map[string]string{"first": "https://example.com/old"},
			items:   []storage.BatchItem{{Key: "first", Value: "https://example.com/new"}},
			wantErr: storage.ErrAlreadyExists,
		},
		{
			name: "rejects duplicate key inside batch",
			items: []storage.BatchItem{
				{Key: "first", Value: "https://example.com/1"},
				{Key: "first", Value: "https://example.com/2"},
			},
			wantErr: storage.ErrAlreadyExists,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			st := New()
			for key, value := range test.initial {
				st.urls[key] = value
			}

			err := st.WriteBatch(t.Context(), test.items)
			if test.wantErr != nil {
				assert.ErrorIs(t, err, test.wantErr)
				assert.Equal(t, len(test.initial), len(st.urls))
				for key, value := range test.initial {
					assert.Equal(t, value, st.urls[key])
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
