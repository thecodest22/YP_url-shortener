package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseShortenBatchRequest(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		wantItems   []shortenBatchItem
		wantError   string
	}{
		{
			name:        "valid batch",
			contentType: "application/json",
			body:        `[ {"correlation_id":"first","original_url":" https://example.com "}, {"correlation_id":"second","original_url":"http://example.org"} ]`,
			wantItems: []shortenBatchItem{
				{CorrelationID: "first", OriginalURL: "https://example.com"},
				{CorrelationID: "second", OriginalURL: "http://example.org"},
			},
		},
		{
			name:        "all validation errors are returned with indexes",
			contentType: "application/json",
			body:        `[ {"correlation_id":"","original_url":"foo"}, {"original_url":"123"} ]`,
			wantError:   "invalid batch: items[0].correlation_id: required; items[0].original_url: url; items[1].correlation_id: required; items[1].original_url: url",
		},
		{
			name:        "empty batch",
			contentType: "application/json",
			body:        `[]`,
			wantError:   "batch must not be empty",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/shorten/batch", strings.NewReader(test.body))
			req.Header.Set("Content-Type", test.contentType)

			items, err := parseShortenBatchRequest(req)
			if test.wantError != "" {
				require.EqualError(t, err, test.wantError)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.wantItems, items)
		})
	}
}
