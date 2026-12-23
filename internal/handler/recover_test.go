package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestRecoverer(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	log := zap.New(core)
	requestID := "request-123"

	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("test panic")
	})
	h := recoverer(log)(next)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", requestID)
	rec := httptest.NewRecorder()

	middleware.RequestID(h).ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Equal(t, "Internal Server Error\n", rec.Body.String())
	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	assert.Equal(t, "panic recovered", entry.Message)
	assert.Equal(t, requestID, entry.ContextMap()["request_id"])
	assert.Equal(t, "test panic", entry.ContextMap()["panic"])
	assert.NotEmpty(t, entry.ContextMap()["stack"])
}

func TestRecovererAfterBufferedResponseIsStillRecoverable(t *testing.T) {
	h := recoverer(zap.NewNop())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		panic("before network response")
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	// Этот тест показывает поведение recoverer с обычным writer-ом:
	// после отправки заголовка изменить 200 на 500 уже нельзя.
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRecovererRethrowsAbortHandler(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	log := zap.New(core)

	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	})
	h := recoverer(log)(next)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	// Recoverer должен пробросить ErrAbortHandler дальше, чтобы панику перехватил net/http.
	// В тесте роль net/http играет внешний recover: ловим панику и проверяем, что это именно ErrAbortHandler.
	var recovered any
	func() {
		defer func() {
			recovered = recover()
		}()
		h.ServeHTTP(rec, req)
	}()

	require.Equal(t, http.ErrAbortHandler, recovered)
	// Ответ не должен ни логироваться, ни подменяться на 500.
	assert.Equal(t, 0, logs.Len())
}
