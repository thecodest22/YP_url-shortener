package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLimitRequestBody(t *testing.T) {
	const maxBodyBytes = 8

	// В каждом тесте создаем хэндлер, который вызовется после тестируемого миддлваря.
	// Уже в том хэндлере будет происходить попытка чтения из обернутого тела и возврат ошибки при превышении размера.
	t.Run("positive: valid body size", func(t *testing.T) {
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			w.WriteHeader(http.StatusNoContent)
		})

		h := limitRequestBody(maxBodyBytes)(next)

		r := httptest.NewRequest(
			http.MethodPost,
			"/test-limit",
			strings.NewReader(strings.Repeat("a", maxBodyBytes)),
		)
		w := httptest.NewRecorder()

		h.ServeHTTP(w, r)

		response := w.Result()
		defer response.Body.Close()

		assert.Equal(t, http.StatusNoContent, response.StatusCode)
	})

	t.Run("negative: body size too big", func(t *testing.T) {
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, err := io.ReadAll(r.Body)

			var maxBytesErr *http.MaxBytesError
			require.ErrorAs(t, err, &maxBytesErr)

			assert.Equal(t, int64(maxBodyBytes), maxBytesErr.Limit)

			w.WriteHeader(http.StatusRequestEntityTooLarge)
		})

		h := limitRequestBody(maxBodyBytes)(next)

		r := httptest.NewRequest(
			http.MethodPost,
			"/test-limit",
			strings.NewReader(strings.Repeat("a", maxBodyBytes+1)),
		)
		w := httptest.NewRecorder()

		h.ServeHTTP(w, r)

		assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	})
}
