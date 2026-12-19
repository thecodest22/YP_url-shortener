package handler

import (
	"net/http"

	"go.uber.org/zap"
)

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	// Явно навесим заголовки, иначе тест падает. Т.к. в миддлваре логирования запроса
	// заюзана обертка chi, получается конфликт с httptest.ResponseRecorder.
	// Обертка перед первой записью тела вызывает WriteHeader(200).
	// А Recorder фиксирует заголовки и уже не определяет тип содержимого автоматически при последующем Write.
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	if _, err := w.Write([]byte("OK")); err != nil {
		h.logger.Error("healthz write failed", requestIDField(r), zap.NamedError("err", err))
	}
}
