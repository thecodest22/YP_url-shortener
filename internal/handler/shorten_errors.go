package handler

import (
	"errors"
	"net/http"

	"github.com/thecodest22/YP_url-shortener/internal/service"
	"go.uber.org/zap"
)

// writeShortenError логирует ошибку Shorten и отправляет HTTP-ответ.
// Вызывается только для ненулевой ошибки.
func (h *handler) writeShortenError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrInvalidURL) {
		h.logger.Debug("invalid url", zap.NamedError("err", err))
		http.Error(w, "invalid url", http.StatusBadRequest)
		return
	}

	h.logger.Error("shorten url", zap.NamedError("err", err))
	http.Error(
		w,
		http.StatusText(http.StatusInternalServerError),
		http.StatusInternalServerError,
	)
}
