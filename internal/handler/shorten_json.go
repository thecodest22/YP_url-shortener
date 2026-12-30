package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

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

// parseShortenJSONRequest достает сокращаемый URL из тела запроса.
func parseShortenJSONRequest(r *http.Request) (shortenRequest, error) {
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
	req, err := parseShortenJSONRequest(r)
	if err != nil {
		h.logger.Debug("bad JSON shorten request", requestIDField(r), zap.NamedError("err", err))
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	// Если все ОК, запускаем функцию сервиса.
	result, err := h.svc.Shorten(r.Context(), req.URL)
	if err != nil {
		h.writeShortenError(w, r, err)
		return
	}

	shortURL, err := url.JoinPath(h.baseURL, result.ShortID)
	if err != nil {
		h.logger.Error(
			"build short url",
			requestIDField(r),
			zap.String("base_url", h.baseURL),
			zap.String("id", result.ShortID),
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
		h.logger.Error("encode shorten response", requestIDField(r), zap.NamedError("err", err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(shortenStatus(result.Created))

	if _, err := w.Write(body); err != nil {
		h.logger.Debug("write shorten response", requestIDField(r), zap.NamedError("err", err))
	}
}
