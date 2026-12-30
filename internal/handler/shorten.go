package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"go.uber.org/zap"
)

// parseShortenRequest - достает сокращаемый URL из тела запроса.
func parseShortenRequest(r *http.Request) (string, error) {
	// NOTE! Тут в байтах отдает, поэтому нужно будет привести к стринге!
	body, err := io.ReadAll(r.Body)
	if err != nil {
		// Ошибка есть, поэтому врапаем ее. Сейчас по ТЗ на любой кривой запрос отдаем 400,
		// но если захотим отловить превышение размера, то достанем через errors.As и отдадим 413.
		return "", fmt.Errorf("read body: %w", err)
	}

	payload := strings.TrimSpace(string(body))
	if payload == "" {
		return "", errors.New("empty body")
	}

	return payload, nil
}

// shorten - обрабатывает запрос на укорачивание URL.
func (h *handler) shorten(w http.ResponseWriter, r *http.Request) {
	originalURL, err := parseShortenRequest(r)
	if err != nil {
		// По ТЗ любая кривой запрос - отдаем 400.
		h.logger.Debug("bad shorten request", requestIDField(r), zap.NamedError("err", err))
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	// Если все ОК, запускаем функцию сервиса.
	result, err := h.svc.Shorten(r.Context(), originalURL)
	if err != nil {
		h.writeShortenError(w, r, err)
		return
	}

	// Соединяем базовый URL со сгенерированным ID, чтобы получить строку, как в ТЗ.
	// Заюзаем либу, т.к. она корректно соединит через слэши. На ошибку отдаем 500.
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

	// Задаем заголовки, отправляем заголовки и ответ.
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(shortenStatus(result.Created))
	// Можно писать через io.WriteString. Она проверяет у писателя метод, позволяющий писать без перевода в байты.
	// Тогда, в отличие от w.Write([]byte(string)), не будет создаваться копия строки.
	// Если же такого метода нет, то она вызовет штатный w.Write([]byte(string)).
	if _, err := io.WriteString(w, shortURL); err != nil {
		// Ошибка при записи - это, скорее всего, уже отключился клиент.
		// Ответ изменить нельзя, можем только залогировать.
		h.logger.Debug("write shorten response", requestIDField(r), zap.NamedError("err", err))
	}
}
