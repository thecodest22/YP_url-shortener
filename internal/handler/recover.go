package handler

import (
	"net/http"
	"runtime/debug"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

// recoverer перехватывает панику в обработке HTTP-запроса, записывает ее в переданный логгер
// и возвращает клиенту Internal Server Error, если ответ еще не начат.
func recoverer(log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// При панике Go разматывает стэк функций, распространяя панику наверх до ее перехвата (если есть перехват).
			// При этом при завершении каждой функции выполняются ее defer'ы.
			// Поэтому перехват паники объявляем через defer, а внутри обрабатываем панику, и дальше она уже не пойдет.
			defer func() {
				if value := recover(); value != nil {
					// http.ErrAbortHandler - сигнал net/http о том, что соединение нужно просто оборвать и при этом
					// ответ не дописывать и не логировать как ошибку сервера. Штатно его обрабатывает сам net/http
					// (если, например, у нас есть прокся на Go, и там это делает httputil.ReverseProxy),
					// поэтому пробрасываем панику дальше, не логируя и не отвечая 500.
					if value == http.ErrAbortHandler {
						panic(value)
					}

					log.Error(
						"panic recovered",
						zap.String("request_id", chimiddleware.GetReqID(r.Context())),
						zap.Any("panic", value),
						zap.ByteString("stack", debug.Stack()),
					)

					// Распространенная подстраховка на случай, если клиент поменял протокол, и у нас уже не HTTP,
					// а, например, WebSocket - тогда писать http-ответ уже нельзя.
					if r.Header.Get("Connection") != "Upgrade" {
						http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
					}
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}
