package handler

import (
	"errors"
	"net/http"

	"go.uber.org/zap"

	"github.com/thecodest22/YP_url-shortener/internal/service"
)

// shortenStatus хэлпер для выбора статуса ответа со ссылкой. Для уже существующего URL по ТЗ возвращаем 409.
func shortenStatus(created bool) int {
	if created {
		return http.StatusCreated
	}
	return http.StatusConflict
}

// writeShortenError - хэлпер, логирует ошибку сокращения URL и отправляет HTTP-ответ.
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
