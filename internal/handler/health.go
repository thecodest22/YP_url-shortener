package handler

import (
	"net/http"

	"go.uber.org/zap"
)

func (h *handler) health(w http.ResponseWriter, _ *http.Request) {
	if _, err := w.Write([]byte("OK")); err != nil {
		h.logger.Error("healthz write failed", zap.NamedError("err", err))
	}
}
