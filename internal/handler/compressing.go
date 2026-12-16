package handler

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"go.uber.org/zap"
)

const defaultAlgoWeight = 1.0

const (
	encodingIdentity = "identity"
	encodingGzip     = "gzip"
	minCompressSize  = 1024
)

var supportedEncodings = []string{encodingGzip}

var (
	ErrAlgoWeightNotFound   = errors.New("algorithm weight not found")
	ErrAlgoWeightInvalid    = errors.New("algorithm weight invalid")
	ErrEncodingNotSupported = errors.New("encoding not supported")
	ErrNoAcceptableEncoding = errors.New("no acceptable response encoding")
)

// extractWeight вытаскивает значение веса из параметров, если оно там есть.
func extractWeight(params string) (float64, error) {
	var weightFound bool
	var weight float64

	for _, p := range strings.Split(params, ";") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}

		key, value, hasValue := strings.Cut(p, "=")
		if !hasValue {
			return 0, ErrAlgoWeightInvalid
		}

		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		// По RFC 9110 у алгоритмов в Accept-Encoding параметр может быть только вес. Остальное не принимаем.
		// Также будем инвалидировать несколько раз указанный вес.
		if key != "q" || weightFound {
			return 0, ErrAlgoWeightInvalid
		}

		// Может прилететь и невалидный формат, и недопустимое значение, и Inf/NaN (они тоже валидно распарсятся).
		w, err := strconv.ParseFloat(value, 64)
		if err != nil ||
			math.IsNaN(w) ||
			w < 0.0 ||
			w > 1.0 {
			return 0, ErrAlgoWeightInvalid
		}

		weight = w
		weightFound = true
	}

	if !weightFound {
		return 0, ErrAlgoWeightNotFound
	}

	return weight, nil
}

// parseAcceptEncoding разбирает заголовки, валидирует и отдает мапу с весами кодировок, заявленными клиентом.
// В кодировки включены также wildcard (*) и identity. Для каждой кодировки выбирается максимальный вес либо 0 (запрет в приоритете).
func parseAcceptEncoding(r *http.Request) (map[string]float64, error) {
	// Через make инициализируется именно пустая мапа, а через "var encoding map[string]float64" инициализируется nil.
	// Чтение из nil map допустимо, но запись вызовет panic.
	encodings := make(map[string]float64)

	// Получаем все заголовки Accept-Encoding.
	// Там могут быть значения с параметрами вроде "gzip, deflate, br;q=1.0, zstd;q=0.8, *;q=0.3, identity;q=0"
	headers := r.Header.Values("Accept-Encoding")
	if len(headers) == 0 {
		return encodings, nil
	}

	// Т.к. может быть несколько заголовков, идем по их списку, а затем по каждому значению из разделенной строки.
	// Значения заголовка и параметры могут прийти криво - с лишними пробелами ("g zip, br ; q =1.0" и т.д.),
	// поэтому после каждой разбивки у каждого элемента придется обрезать пробелы. Технически можно вырезать пробелы
	// сразу у всех строки, но так делать не рекомендуется, т.к. тогда кривой "g zip" превратится в валидный "gzip".
	for _, h := range headers {
		for _, val := range strings.Split(strings.ToLower(h), ",") {
			val = strings.TrimSpace(val)
			if val == "" {
				continue
			}

			algo, params, hasParams := strings.Cut(val, ";")
			algo = strings.TrimSpace(algo)
			if algo == "" {
				continue
			}

			// Если у алгоса есть параметры, пытаемся найти значение веса,
			// а если параметров нет или вес не указан в параметрах, считаем его за 1.
			weight := defaultAlgoWeight
			if hasParams {
				paramsWeight, err := extractWeight(params)
				if errors.Is(err, ErrAlgoWeightInvalid) {
					return nil, fmt.Errorf("parse encoding %q: %w", algo, err)
				}
				if !errors.Is(err, ErrAlgoWeightNotFound) {
					weight = paramsWeight
				}
			}

			// Проверяем, нет ли уже данного алгоса в мапе. Если есть и значение нулевое - это явный запрет
			// использовать данный алгос. Тогда пропускаем итерацию.
			w, seen := encodings[algo]
			if seen && w == 0 {
				continue
			}

			// Если вес ненулевой, сравниваем с существующим в мапе и кладем максимальный из них (ноль у существующего обработан выше).
			// Если вес 0, это явный запрет на использование алгоса, тогда кладем 0.
			if weight > 0 {
				weight = max(w, weight)
			}
			encodings[algo] = weight
		}
	}

	return encodings, nil
}

// responseEncodingPolicy результат обработки мапы с весами после разбора Accept-Encoding.
// По нему вместе с другими условиями решаем, сжимать ли ответ и чем именно.
type responseEncodingPolicy struct {
	gzipWeight     float64
	identityWeight float64
}

// fromMap резолвит значения полей из мапы кодировок с весами
func (p *responseEncodingPolicy) fromMap(weights map[string]float64) {
	p.gzipWeight = 0
	p.identityWeight = 1

	wildcard, hasWildcard := weights["*"]

	if weight, ok := weights[encodingGzip]; ok {
		p.gzipWeight = weight
	} else if hasWildcard {
		p.gzipWeight = wildcard
	}

	if weight, ok := weights[encodingIdentity]; ok {
		p.identityWeight = weight
	} else if hasWildcard {
		p.identityWeight = wildcard
	}
}

// isAcceptable определяет, применима ли хоть одна из кодировок либо identity.
func (p *responseEncodingPolicy) isAcceptable() bool {
	return p.gzipWeight > 0 || p.identityWeight > 0
}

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
				return nil, fmt.Errorf("unsupported content encoding %q: %w", val, ErrEncodingNotSupported)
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
				log.Debug("invalid content-encoding", zap.NamedError("err", err))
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
				log.Debug("failed to build body readers chain", zap.NamedError("err", err))
				http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
				return
			}

			// Закрываем цепочку читателей.
			defer func() {
				if err := reader.Close(); err != nil {
					log.Error("failed to close reader chain", zap.NamedError("err", err))
				}
			}()

			r.Body = reader
			next.ServeHTTP(w, r)
		})
	}
}

// responseInfo данные ответа.
type responseInfo struct {
	method      string
	contentType string
	size        int64
	statusCode  int
	hasEncoding bool
}

// chooseResponseEncoding выбирает кодировку тела ответа исходя из политики и данных ответа.
func chooseResponseEncoding(policy responseEncodingPolicy, info responseInfo) (string, error) {
	// У этих ответов нет тела, которое нужно сжимать. Значение identity
	// означает для вызывающего middleware "не применять gzip".
	if info.method == http.MethodHead ||
		info.statusCode == http.StatusNoContent ||
		info.statusCode == http.StatusNotModified {
		return encodingIdentity, nil
	}

	// Не меняем ответ, который уже закодирован.
	if info.hasEncoding {
		return encodingIdentity, nil
	}

	mediaType, _, err := mime.ParseMediaType(info.contentType)
	compressible := err == nil &&
		(mediaType == "text/plain" || mediaType == "text/html" || mediaType == "application/json")

	// Если identity разрешен, то также узнаем, можем ли сжать ответ и тогда выбираем в зависимости от веса.
	if policy.identityWeight > 0 {
		gzipAllowed := policy.gzipWeight > 0 && compressible && info.size >= minCompressSize

		if gzipAllowed && policy.gzipWeight >= policy.identityWeight {
			return encodingGzip, nil
		}

		return encodingIdentity, nil
	}

	// Если identity явно запрещен, то ответ нужно сжать, даже если он маленький, иначе это будет недопустимый ответ.
	// Но если мы не можем сжать ответ, отдадим ошибку.
	if policy.gzipWeight > 0 && compressible {
		return encodingGzip, nil
	}

	return "", ErrNoAcceptableEncoding
}

// bufferedResponseWriter буферизованный писатель для перехвата ответа и фиксации его данных перед возможным сжатием.
// Реализует интерфейс http.ResponseWriter, но пишет заголовки и тело не в сокет клиенту, а в себя.
// Затем сжимаем данные, если нужно, и только потом передаем реальному писателю.
type bufferedResponseWriter struct {
	header      http.Header
	body        bytes.Buffer
	statusCode  int
	wroteHeader bool
}

// Header возвращает http.Header из буферизованного писателя.
func (b *bufferedResponseWriter) Header() http.Header {
	return b.header
}

// WriteHeader сохраняет код ответа в буферизованный писатель.
func (b *bufferedResponseWriter) WriteHeader(statusCode int) {
	if b.wroteHeader {
		return
	}

	b.statusCode = statusCode
	b.wroteHeader = true
}

// Write записываем данные в буферизованное тело писателя. Если до этого не был вызван WriteHeader, сохраняет код 200.
func (b *bufferedResponseWriter) Write(p []byte) (int, error) {
	if !b.wroteHeader {
		b.WriteHeader(http.StatusOK)
	}

	return b.body.Write(p)
}

// status возвращает сохраненный код ответа либо 200, если не был вызван WriteHeader.
func (b *bufferedResponseWriter) status() int {
	if b.statusCode == 0 {
		return http.StatusOK
	}

	return b.statusCode
}

// writeResponse записывает ответ из сохраненных данных через реального писателя.
// Пишутся заголовки, код ответа и сам ответ.
func (b *bufferedResponseWriter) writeResponse(w http.ResponseWriter, method string) error {
	// Перебрасываем заголовки.
	for key, values := range b.header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}

	// Пишем код ответа.
	status := b.status()
	w.WriteHeader(status)

	// Если у нас HEAD-запрос или статусы 204/304, то писать в теле нечего.
	if method == http.MethodHead ||
		status == http.StatusNoContent ||
		status == http.StatusNotModified {
		return nil
	}

	// Отправляем тело.
	_, err := w.Write(b.body.Bytes())
	return err
}

// compressGzip сжимает тело ответа и устанавливает заголовки кодировки и длины ответа.
func (b *bufferedResponseWriter) compressGzip() error {
	// Создаем отдельный буфер для сжатых данных.
	// Перезапись тела прямо в b.body невозможна, потому что тогда сжатые данные будут дописываться к исходным.
	var compressed bytes.Buffer

	writer := gzip.NewWriter(&compressed)

	// Передаем писателю исходное тело ответа.
	if _, err := writer.Write(b.body.Bytes()); err != nil {
		_ = writer.Close()
		return fmt.Errorf("compress response body: %w", err)
	}

	// Close завершает gzip-поток, записывает оставшиеся данные и контрольную сумму.
	// Вызываем именно так, а не defer'ом, т.к. нам нужно полностью сформировать результат до присвоения нашему body!
	if err := writer.Close(); err != nil {
		return fmt.Errorf("close gzip writer: %w", err)
	}

	// Заменяем исходное тело сжатым.
	b.body = compressed

	// Обновляем заголовки ответа - ставим свою кодировку и пересчитываем длину.
	b.header.Set("Content-Encoding", encodingGzip)
	b.header.Set("Content-Length", strconv.Itoa(b.body.Len()))

	return nil
}

// newBufferedResponseWriter конструктор буферизованного писателя.
func newBufferedResponseWriter() *bufferedResponseWriter {
	// Явно инициализируем только http.Header. Т.к. это именованный тип мапы, без инициализации получим там nil.
	// Нулевые значения остальных полей уже пригодны для работы.
	return &bufferedResponseWriter{
		header: make(http.Header),
	}
}

// compressResponse миддлварь для сжатия тела ответа.
func compressResponse(log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Разбираем заголовки, смотрим на ошибки. Если ошибка парсинга, отдаем 400.
			encodings, err := parseAcceptEncoding(r)
			if err != nil {
				log.Debug("invalid accept encoding", zap.NamedError("err", err))
				http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
				return
			}

			// Формируем политику сжатия.
			// Если не можем ответить ни одним из разрешенных и поддерживаемых способов, отдаем 406.
			encodingPolicy := responseEncodingPolicy{}
			encodingPolicy.fromMap(encodings)
			if !encodingPolicy.isAcceptable() {
				log.Debug("requested encodings are not acceptable")
				http.Error(w, http.StatusText(http.StatusNotAcceptable), http.StatusNotAcceptable)
				return
			}

			// Создаем буферизованный писатель. Он реализует интерфейс, но реально не пишет в сокет,
			// а накапливает данные внутри себя. Таким образом, ответ не сразу попадет клиенту,
			// а у нас будет возможность оценить данные и решить, нужно сжимать ли ответ.
			buffered := newBufferedResponseWriter()
			next.ServeHTTP(buffered, r)

			// После обработки запроса хэндлером решаем, что делать с ответом, исходя из самого запроса,
			// свойств тела ответа и политики.
			encoding, err := chooseResponseEncoding(
				encodingPolicy,
				responseInfo{
					method:      r.Method,
					contentType: buffered.Header().Get("Content-Type"),
					size:        int64(buffered.body.Len()),
					statusCode:  buffered.status(),
					hasEncoding: buffered.Header().Get("Content-Encoding") != "",
				},
			)
			if err != nil {
				log.Debug(
					"unable to choose response encoding due to incompatibility between response and encoding policy",
					zap.NamedError("err", err),
				)
				http.Error(w, http.StatusText(http.StatusNotAcceptable), http.StatusNotAcceptable)
				return
			}

			// Добавляем (не затирая возможный существующий!) заголовок, чтобы возможный кэширующий прокси разделял кэш
			// не только по URL, но и по кодировке, иначе отдаст кэш клиенту, не поддерживающему эту кодировку!
			buffered.Header().Add("Vary", "Accept-Encoding")

			if encoding == encodingGzip {
				if err := buffered.compressGzip(); err != nil {
					log.Error("failed to compress response", zap.NamedError("err", err))
					http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
					return
				}
			}

			if err := buffered.writeResponse(w, r.Method); err != nil {
				log.Error("failed to write response", zap.NamedError("err", err))
			}
		})
	}
}
