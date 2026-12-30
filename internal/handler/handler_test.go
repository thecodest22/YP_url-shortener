// Переиспользуемые сущности для тестов данного пакета.
package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/thecodest22/YP_url-shortener/internal/service"
	"github.com/thecodest22/YP_url-shortener/internal/testutil"
)

const baseURL = "http://test"

// Структуры для описания работы методов сервиса:
// фиксация принятых аргументов и количества вызовов, настройка возвращаемых данных, и т.д.
// ---------------------
type mockShorten struct {
	argURL string
	retID  string
	retErr error
	calls  uint8
}

type mockResolve struct {
	argID  string
	retURL string
	retErr error
	calls  uint8
}

// ---------------------

// mockURLShortener. Мок для сервиса, чтобы подменить вызовы в хэндлере.
type mockURLShortener struct {
	sht mockShorten
	res mockResolve
}

// Объявляем методы на моке сервиса, чтобы он имплементировал ожидаемый интерфейс,
// возвращал какие-то преднастроенные данные, но реально ничего не делал (походы в хранилище и т.д.).
// ---------------------
func (s *mockURLShortener) Shorten(_ context.Context, url string) (service.ShortenResult, error) {
	s.sht.calls++
	s.sht.argURL = url
	return service.ShortenResult{ShortID: s.sht.retID, Created: s.sht.retErr == nil}, s.sht.retErr
}

func (s *mockURLShortener) Resolve(_ context.Context, id string) (string, error) {
	s.res.calls++
	s.res.argID = id
	return s.res.retURL, s.res.retErr
}

func (s *mockURLShortener) ShortenBatch(_ context.Context, _ []string) ([]service.ShortenResult, error) {
	return nil, nil
}

func TestNewRouter(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr testutil.ErrorCheck
	}{
		{
			name: "positive: valid URL with http scheme",
			cfg: Config{
				BaseURL: "http://localhost:8080",
			},
			wantErr: nil,
		},
		{
			name: "positive: valid URL with https scheme",
			cfg: Config{
				BaseURL: "https://google.com",
			},
			wantErr: nil,
		},
		{
			name: "negative: not a URL",
			cfg: Config{
				BaseURL: "foo",
			},
			wantErr: testutil.ErrorIs(errUnsupportedURLScheme),
		},
		{
			name: "negative: unsupported scheme",
			cfg: Config{
				BaseURL: "ftp://foo.com",
			},
			wantErr: testutil.ErrorIs(errUnsupportedURLScheme),
		},
		{
			name: "negative: missing hostname",
			cfg: Config{
				BaseURL: "https:///foo",
			},
			wantErr: testutil.ErrorIs(errMissingURLHostname),
		},
		{
			name: "negative: invalid URL escape",
			cfg: Config{
				BaseURL: "http://example.com/%zz",
			},
			wantErr: testutil.ErrorAs[*url.Error],
		},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test #%d %s", i+1, test.name), func(t *testing.T) {

			router, err := NewRouter(nil, nil, nil, test.cfg)

			// ------- Проверки -------
			if test.wantErr != nil {
				test.wantErr(t, err)
				assert.Nil(t, router)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, router)
		})
	}
}

func TestRouter_Routing(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
	}{
		{
			name:       "positive: valid path and method",
			method:     http.MethodGet,
			path:       "/healthz",
			wantStatus: http.StatusOK,
		},
		{
			name:       "positive: HEAD request to healthz",
			method:     http.MethodHead,
			path:       "/healthz",
			wantStatus: http.StatusOK,
		},
		{
			name:       "negative: not existing path",
			method:     http.MethodGet,
			path:       "/not-existing/path",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "negative: not existing path",
			method:     http.MethodPost,
			path:       "/not-existing/path",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "negative: not allowed method",
			method:     http.MethodPut,
			path:       "/",
			wantStatus: http.StatusMethodNotAllowed,
		},
	}

	logger := zap.NewNop() // Пустой логгер, который ничего не делает.
	cfg := Config{
		BaseURL: baseURL,
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test #%d %s", i+1, test.name), func(t *testing.T) {
			svc := &mockURLShortener{}

			router, err := NewRouter(logger, svc, nil, cfg)
			require.NoError(t, err, "router init failed")

			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(test.method, baseURL+test.path, nil))

			response := w.Result()
			defer response.Body.Close()

			// ------- Проверки -------
			assert.Equal(t, test.wantStatus, response.StatusCode, "unexpected status code")
			assert.Zero(t, svc.sht.calls, "Shorten must not be called")
			assert.Zero(t, svc.res.calls, "Resolve must not be called")
		})
	}
}
