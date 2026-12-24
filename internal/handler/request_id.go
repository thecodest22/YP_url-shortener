package handler

import (
	"net/http"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

// requestIDField хэлпер для извлечения ID запроса из контекста.
func requestIDField(r *http.Request) zap.Field {
	return zap.String("request_id", chimiddleware.GetReqID(r.Context()))
}
