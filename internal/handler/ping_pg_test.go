package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type mockPinger struct {
	err         error
	calls       int
	hasDeadline bool
}

func (m *mockPinger) Ping(ctx context.Context) error {
	m.calls++
	_, m.hasDeadline = ctx.Deadline()
	return m.err
}

func TestPingPGWithoutDatabase(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	router, err := NewRouter(zap.New(core), nil, nil, Config{BaseURL: baseURL})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("X-Request-ID", "ping-no-db")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Equal(t, "Internal Server Error\n", w.Body.String())
	// При панике клиент тоже получил бы 500, поэтому проверяем причину в логе.
	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	assert.Equal(t, "postgres is not configured", entry.Message)
	assert.Equal(t, "ping-no-db", entry.ContextMap()["request_id"])
}

func TestPingPG(t *testing.T) {
	tests := []struct {
		name       string
		pingErr    error
		wantStatus int
		wantBody   string
	}{
		{"available", nil, http.StatusOK, "OK"},
		{"unavailable", errors.New("connection refused"), http.StatusInternalServerError, "Internal Server Error\n"},
		{"timeout", context.DeadlineExceeded, http.StatusInternalServerError, "Internal Server Error\n"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pgDB := &mockPinger{err: test.pingErr}
			core, logs := observer.New(zap.ErrorLevel)
			router, err := NewRouter(zap.New(core), nil, pgDB, Config{BaseURL: baseURL})
			require.NoError(t, err)

			req := httptest.NewRequest(http.MethodGet, "/ping", nil)
			req.Header.Set("X-Request-ID", "ping-123")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			assert.Equal(t, 1, pgDB.calls)
			assert.True(t, pgDB.hasDeadline)
			assert.Equal(t, test.wantStatus, w.Code)
			assert.Equal(t, test.wantBody, w.Body.String())
			if test.pingErr == nil {
				assert.Zero(t, logs.Len())
				return
			}

			require.Equal(t, 1, logs.Len())
			fields := logs.All()[0].ContextMap()
			assert.Equal(t, "ping-123", fields["request_id"])
			assert.Equal(t, test.pingErr.Error(), fields["err"])
		})
	}
}
