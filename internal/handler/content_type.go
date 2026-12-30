package handler

import (
	"mime"
	"net/http"

	"go.uber.org/zap"
)

// isContentType проверяет, соответствует ли Content-Type запроса ожидаемому.
// Проверка регистронезависимая, параметры заголовка игнорируются (charset и т.д.).
func isContentType(contentType, expected string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == expected
}

// isPlainText проверяет, является ли Content-Type запроса text/plain.
func isPlainText(contentType string) bool {
	return isContentType(contentType, "text/plain")
}

// isAppJSON проверяет, является ли Content-Type запроса application/json.
func isAppJSON(contentType string) bool {
	return isContentType(contentType, "application/json")
}

// requireContentType пропускает запрос дальше только с ожидаемым Content-Type.
// Согласно ТЗ при ошибке возвращаем 400 Bad Request.
func requireContentType(log *zap.Logger, expected string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isContentType(r.Header.Get("Content-Type"), expected) {
				log.Debug(
					"unsupported content type",
					requestIDField(r),
					zap.String("expected", expected),
					zap.String("actual", r.Header.Get("Content-Type")),
				)
				http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
