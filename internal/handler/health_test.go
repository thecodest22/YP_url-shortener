package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestStatusHandler(t *testing.T) {
	type want struct {
		code        int
		response    string
		contentType string
	}

	tests := []struct {
		name string
		want want
	}{
		{
			name: "positive test",
			want: want{
				code:        http.StatusOK,
				response:    "OK",
				contentType: "text/plain; charset=utf-8",
			},
		},
	}

	logger := zap.NewNop() // Пустой логгер, который ничего не делает.
	cfg := Config{
		BaseURL: baseURL,
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Создаем тестовый запрос из специальной либы. Он отдает тот же Request,
			// что и для боевого кода, со всеми полями и методами.
			request := httptest.NewRequest(http.MethodGet, "/healthz", nil)

			// Создаем ResponseRecorder. Он реализует интерфейс http.ResponseWriter,
			// как в боевом коде.
			w := httptest.NewRecorder()

			// Функция "healthz" не работает с сервисом, поэтому передаем nil вместо сервиса.
			router, err := NewRouter(logger, nil, nil, cfg)
			require.NoError(t, err, "router init failed")

			// Вызовем не просто метод на структуре хэндлера, а именно через ServeHTTP,
			// поскольку так мы проверим еще и правильность маршрута, и допустимость метода.
			router.ServeHTTP(w, request)

			// Вызываем Result(), он отдаст нам *http.Response - как в боевом коде.
			// Из него будем читать, что вернул хэндлер и проверять результат.
			response := w.Result()
			defer response.Body.Close()

			// ------ Проверки -------
			assert.Equal(t, test.want.code, response.StatusCode, "unexpected status code")
			assert.Equal(t, test.want.contentType, response.Header.Get("Content-Type"), "unexpected content type")
			resBody, err := io.ReadAll(response.Body)
			assert.NoError(t, err)
			assert.Equal(t, test.want.response, string(resBody), "unexpected response body")
		})
	}
}
