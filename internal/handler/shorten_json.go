package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/thecodest22/YP_url-shortener/internal/service"
	"go.uber.org/zap"
)

// shortenRequest тело запроса к API-ручке "shorten"
type shortenRequest struct {
	URL string `json:"url"`
}

// shortenResponse тело ответа от API-ручки "shorten"
type shortenResponse struct {
	Result string `json:"result"`
}

func (req *shortenRequest) UnmarshalJSON(data []byte) error {
	// Подменяем тип, иначе уйдем в рекурсию при вызове json.Unmarshal() на этот же тип.
	// У нового типа будут те же поля, но не будет методов.
	type plainRequest shortenRequest

	// Вызываем обычный демаршаллинг, а потом меняем, что нам нужно.
	var decoded plainRequest
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	// Обрезаем пробелы
	decoded.URL = strings.TrimSpace(decoded.URL)

	// Теперь приводим тип обратно и присваиваем результат по указателю
	*req = shortenRequest(decoded)

	return nil
}

// isAppJSON проверяет, является ли Content-Type "application/json".
func isAppJSON(contentType string) bool {
	// Распарсим значение, игнорируя возможные параметры. Проверка будет регистронезависимой.
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == "application/json"
}

// parseShortenJSONRequest достает сокращаемый URL из тела запроса.
func parseShortenJSONRequest(
	w http.ResponseWriter,
	r *http.Request,
) (shortenRequest, error) {
	// Проверяем заголовок "Content-Type"
	if ct := r.Header.Get("Content-Type"); !isAppJSON(ct) {
		return shortenRequest{}, fmt.Errorf("unsupported content type %q", ct)
	}

	r.Body = http.MaxBytesReader(w, r.Body, bodyMaxBytes)

	body, err := io.ReadAll(r.Body)
	if err != nil {
		return shortenRequest{}, fmt.Errorf("read body: %w", err)
	}

	var req shortenRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return shortenRequest{}, fmt.Errorf("decode JSON: %w", err)
	}

	return req, nil
}

// shortenJSON обрабатывает запрос на укорачивание URL.
func (h *handler) shortenJSON(w http.ResponseWriter, r *http.Request) {
	req, err := parseShortenJSONRequest(w, r)
	if err != nil {
		h.logger.Debug("bad JSON shorten request", zap.NamedError("err", err))
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	// Если все ОК, запускаем функцию сервиса.
	id, err := h.svc.Shorten(r.Context(), req.URL)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidURL):
			h.logger.Debug("invalid url", zap.NamedError("err", err))
			http.Error(w, "invalid url", http.StatusBadRequest)

		case errors.Is(err, service.ErrIDGenerationExhausted):
			h.logger.Error("shorten url", zap.NamedError("err", err))
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)

		default:
			h.logger.Error("shorten url", zap.NamedError("err", err))
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		}
		return
	}

	shortURL, err := url.JoinPath(h.baseURL, id)
	if err != nil {
		h.logger.Error(
			"build short url",
			zap.String("base_url", h.baseURL),
			zap.String("id", id),
			zap.NamedError("err", err),
		)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	response := shortenResponse{
		Result: shortURL,
	}

	body, err := json.Marshal(response)
	if err != nil {
		h.logger.Error("encode shorten response", zap.NamedError("err", err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	if _, err := w.Write(body); err != nil {
		h.logger.Debug("write shorten response", zap.NamedError("err", err))
	}
}
