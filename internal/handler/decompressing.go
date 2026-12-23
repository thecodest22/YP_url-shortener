package handler

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"go.uber.org/zap"
)

var supportedEncodings = []string{encodingGzip}

var errEncodingNotSupported = errors.New("encoding not supported")

// parseContentEncoding разбирает заголовки, валидирует и отдает список кодировок, которыми клиент сжал тело запроса.
// Кодировки в списке идут в порядке их применения клиентом.
func parseContentEncoding(r *http.Request, supported []string) ([]string, error) {
	encodings := make([]string, 0)

	headers := r.Header.Values("Content-Encoding")
	if len(headers) == 0 {
		return encodings, nil
	}

	for _, h := range headers {
		for _, val := range strings.Split(h, ",") {
			val = strings.ToLower(strings.TrimSpace(val))
			if val == "" || !slices.Contains(supported, val) {
				return nil, fmt.Errorf("unsupported content encoding %q: %w", val, errEncodingNotSupported)
			}
			encodings = append(encodings, val)
		}
	}

	return encodings, nil
}

// chainedReadCloser конечный читатель цепочки, умеющий закрывать всю цепочку читателей.
type chainedReadCloser struct {
	reader  io.Reader
	closers []io.Closer
}

func (c *chainedReadCloser) Read(p []byte) (int, error) {
	return c.reader.Read(p)
}

func (c *chainedReadCloser) Close() error {
	return closeAll(c.closers)
}

// closeAll вызывает Close у всех ресурсов в слайсе с конца к началу.
// Если при закрытии произошли ошибки, возвращает первую из них.
func closeAll(closers []io.Closer) error {
	var firstErr error

	for i := len(closers) - 1; i >= 0; i-- {
		if err := closers[i].Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return firstErr
}

func buildReaderChain(reader io.ReadCloser, encodings []string) (io.ReadCloser, error) {
	// r указывает на внешний reader строящейся цепочки.
	r := reader

	// Исходный читатель добавляем сразу (обычно, это и есть тело запроса).
	// Поэтому при любой ошибке его можно закрыть тем же closeAll, что и уже созданные gzip-reader-ы.
	closers := []io.Closer{reader}

	// Идем циклом по кодировкам в обратном порядке, создаем читателя для каждой кодировки.
	for i := len(encodings) - 1; i >= 0; i-- {
		switch encodings[i] {
		case encodingGzip:
			// При создании gzip.NewReader сразу читает заголовки и упадет, если клиент на самом деле передал не gzip.
			gzipReader, err := gzip.NewReader(r)
			if err != nil {
				_ = closeAll(closers)
				return nil, err
			}

			r = gzipReader
			closers = append(closers, gzipReader)
		}
	}

	return &chainedReadCloser{
		reader:  r,
		closers: closers,
	}, nil
}

// decompressRequest миддлварь для обработки запросов со сжатым телом.
func decompressRequest(log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Проверяем, сжато ли тело и поддерживает ли сервис кодировки сжатия.
			contentEncodings, err := parseContentEncoding(r, supportedEncodings)
			if err != nil {
				log.Debug("invalid content-encoding", requestIDField(r), zap.NamedError("err", err))
				http.Error(w, http.StatusText(http.StatusUnsupportedMediaType), http.StatusUnsupportedMediaType)
				return
			}

			// Если сжатия нет, получим пустой слайс кодировок. Тогда просто передаем запрос дальше.
			if len(contentEncodings) == 0 {
				next.ServeHTTP(w, r)
				return
			}
			// Создаем цепочку оберток-читателей и результатом подменяем тело запроса.
			// Хендлер это примет, т.к. он ждет любой интерфейс, реализующий Read и Close.
			reader, err := buildReaderChain(r.Body, contentEncodings)
			if err != nil {
				log.Debug("failed to build body readers chain", requestIDField(r), zap.NamedError("err", err))
				http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
				return
			}

			// Закрываем цепочку читателей.
			defer func() {
				if err := reader.Close(); err != nil {
					log.Error("failed to close reader chain", requestIDField(r), zap.NamedError("err", err))
				}
			}()

			r.Body = reader
			next.ServeHTTP(w, r)
		})
	}
}
