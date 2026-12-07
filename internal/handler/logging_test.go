package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestRequestLogger(t *testing.T) {
	// Получаем механизм записи "core" и хранилище записей "logs". Эта штука полезна для тестов,
	// т.к. zaptest/observer он собирает записи в памяти вместе с уровнем, сообщением и полями,
	// и нам не нужно перехватывать stdout и разбирать JSON.
	core, logs := observer.New(zapcore.DebugLevel)

	// Создаем настоящий zap-логгер без пресетов настроек, пишущий в observer.
	// Наш конструктор логгера тут не нужен, т.к. тут проверяем поведение middleware независимо от настроек вывода.
	log := zap.New(core)

	// Создаем "хэндлер", который будет что-то отвечать и писать, а мы будем проверять результат сработки миддлварей.
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Проверяем, что chimiddleware.GetReqID видит правильный ID запроса (передадим явно в заголовках).
		assert.Equal(t, "test-request-id", chimiddleware.GetReqID(r.Context()))

		// В этом месте запись в логах еще не должна появиться.
		assert.Equal(t, 0, logs.Len())

		// Накидываем заголовки, пишем статус и ответ.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		_, err := w.Write([]byte("Привет")) // Именно НЕ-ASCII, чтобы потом проверить длину в байтах, а не в символах!
		require.NoError(t, err)
	})

	// Создаем хэндлер, обернутый нужными миддлварями - RequestID и нашим логгером запроса.
	h := chimiddleware.RequestID(requestLogger(log)(next))

	// Создаем тестовый запрос и писатель. Кидаем в заголовок тот ID запроса, который должен поймать chimiddleware.GetReqID.
	req := httptest.NewRequest(http.MethodPost, "/example?source=test", nil)
	req.Header.Set("X-Request-ID", "test-request-id")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	// Middleware сохранил результат работы следующего хендлера.
	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "Привет", rec.Body.String())

	// Происходит только одна запись в логи.
	entries := logs.All()
	require.Len(t, entries, 1)

	// Запись уровня INFO (так по ТЗ) и наше сообщение.
	entry := entries[0]
	assert.Equal(t, zapcore.InfoLevel, entry.Level)
	assert.Equal(t, "request completed", entry.Message)

	// Проверяем остальные поля в логе.
	fields := entry.ContextMap()
	assert.Equal(t, "test-request-id", fields["request_id"])
	assert.Equal(t, http.MethodPost, fields["method"])
	assert.Equal(t, "/example?source=test", fields["uri"])
	assert.Equal(t, int64(http.StatusCreated), fields["status"])
	assert.Equal(t, int64(len("Привет")), fields["size"])

	// Проверяем, что время запроса - действительно time.Duration
	duration, ok := fields["duration"].(time.Duration)
	require.True(t, ok, "duration must have type time.Duration")
	assert.GreaterOrEqual(t, duration, time.Duration(0))
}
