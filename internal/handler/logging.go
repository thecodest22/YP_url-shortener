package handler

import (
	"net/http"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

// requestLogger миддлварь для логирования запроса и ответа.
func requestLogger(log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			method := r.Method
			uri := r.URL.RequestURI()
			requestID := chimiddleware.GetReqID(r.Context())

			// Обертка от chi, расширяющая возможности работы с обычным ResponseWriter.
			// Здесь полезна тем, что позволяет запомнить статус ответа и его размер
			// до того, как они уйдут в TCP-сокет. Это нужно для логирования.
			// r.ProtoMajor - мажорная версия HTTP (1 для HTTP/1.1 и 2 для HTTP/2).
			// Chi учитывает ее при выборе реализации обертки.
			ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)

			// Передаем сюда не исходный писатель, а именно обертку, иначе запись пройдет мимо нее.
			next.ServeHTTP(ww, r)

			duration := time.Since(start)

			// Если хендлер сразу вызывает Write, не устанавливая статус, обертка покажет неявный статус 200.
			// Но если хендлер вообще ничего не записал, ww.Status() останется равным 0,
			// хотя при обычном завершении такого хэндлера net/http отправит 200, поэтому тут тоже корректируем:
			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}

			// Получаем размер тела ответа. Но у нас на роутере заюзан middleware.GetHead,
			// а он направляет HEAD-запросы GET-хендлеру. GET-хэндлер может вызвать Write(),
			// но HTTP-сервер не отправит тело клиенту. Поэтому для HEAD явно записываем размер 0 (тела нет).
			size := ww.BytesWritten()
			if method == http.MethodHead {
				size = 0
			}

			log.Info("request completed",
				zap.String("request_id", requestID),
				zap.String("method", method),
				zap.String("uri", uri),
				zap.Duration("duration", duration),
				zap.Int("status", status),
				zap.Int("size", size),
			)
		})
	}
}
