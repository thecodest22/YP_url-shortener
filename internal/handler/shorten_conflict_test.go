package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/thecodest22/YP_url-shortener/internal/service"
	"github.com/thecodest22/YP_url-shortener/internal/storage/memory"
)

func TestShortenConflict(t *testing.T) {
	router, err := NewRouter(zap.NewNop(), service.NewURLShortener(memory.New()), nil, Config{BaseURL: baseURL})
	require.NoError(t, err)
	post := func(path, contentType, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	const original = "https://example.org/one"
	first := post("/", "text/plain", original)
	require.Equal(t, http.StatusCreated, first.Code)
	short := first.Body.String()
	require.True(t, strings.HasPrefix(short, baseURL+"/"))

	text := post("/", "text/plain", original)
	assert.Equal(t, http.StatusConflict, text.Code)
	assert.Equal(t, "text/plain; charset=utf-8", text.Header().Get("Content-Type"))
	assert.Equal(t, short, text.Body.String())

	jsonResp := post("/api/shorten", "application/json", `{"url":"https://example.org/one"}`)
	assert.Equal(t, http.StatusConflict, jsonResp.Code)
	assert.Equal(t, "application/json", jsonResp.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"result":"`+short+`"}`, jsonResp.Body.String())
}
