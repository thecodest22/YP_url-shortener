package handler

import (
	"errors"
	"net/http"

	"go.uber.org/zap"

	"github.com/thecodest22/YP_url-shortener/internal/service"
)

// writeShortenError логирует ошибку Shorten и отправляет HTTP-ответ.
// Вызывается только для ненулевой ошибки.
func (h *handler) writeShortenError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, service.ErrInvalidURL) {
		h.logger.Debug("invalid url", requestIDField(r), zap.NamedError("err", err))
		http.Error(w, "invalid url", http.StatusBadRequest)
		return
	}

	h.logger.Error("shorten url", requestIDField(r), zap.NamedError("err", err))
	http.Error(
		w,
		http.StatusText(http.StatusInternalServerError),
		http.StatusInternalServerError,
	)
}
