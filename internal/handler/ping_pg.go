package handler

import (
	"context"
	"net/http"
	"time"

	"go.uber.org/zap"
)

const pingTimeout = 3 * time.Second

func (h *handler) pingPG(w http.ResponseWriter, r *http.Request) {
	if h.pgDB == nil {
		h.logger.Error("postgres is not configured", requestIDField(r))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), pingTimeout)
	defer cancel()

	if err := h.pgDB.Ping(ctx); err != nil {
		h.logger.Error("postgres ping failed", requestIDField(r), zap.NamedError("err", err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	if _, err := w.Write([]byte("OK")); err != nil {
		h.logger.Error("ping PG write failed", requestIDField(r), zap.NamedError("err", err))
	}
}
