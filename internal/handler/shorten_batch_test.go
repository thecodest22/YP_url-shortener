package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"github.com/thecodest22/YP_url-shortener/internal/service"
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

func TestShortenBatchHandler(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := NewMockURLShortener(ctrl)
	svc.EXPECT().
		ShortenBatch(gomock.Any(), []string{"https://example.com/one", "https://example.com/two"}).
		Return([]service.ShortenResult{
			{ShortID: "first123", Created: false},
			{ShortID: "second12", Created: true},
		}, nil)

	router, err := NewRouter(zap.NewNop(), svc, nil, Config{BaseURL: baseURL})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/shorten/batch", strings.NewReader(`[
		{"correlation_id":"client-two","original_url":"https://example.com/one"},
		{"correlation_id":"client-one","original_url":"https://example.com/two"}
	]`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.JSONEq(t, `[
		{"correlation_id":"client-two","short_url":"http://test/first123"},
		{"correlation_id":"client-one","short_url":"http://test/second12"}
	]`, rec.Body.String())
}

func TestShortenBatchHandlerReturnsIndexedBusinessErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := NewMockURLShortener(ctrl)
	svc.EXPECT().
		ShortenBatch(gomock.Any(), []string{"https://example.com/one", "https://example.com/two"}).
		Return(nil, service.BatchValidationErrors{
			{Index: 0, Err: errors.New("invalid url")},
			{Index: 1, Err: errors.New("unsupported scheme")},
		})

	router, err := NewRouter(zap.NewNop(), svc, nil, Config{BaseURL: baseURL})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/shorten/batch", strings.NewReader(`[
		{"correlation_id":"one","original_url":"https://example.com/one"},
		{"correlation_id":"two","original_url":"https://example.com/two"}
	]`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "items[0].original_url: invalid url; items[1].original_url: unsupported scheme\n", rec.Body.String())
}
