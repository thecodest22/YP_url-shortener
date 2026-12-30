package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-playground/validator/v10"
	"go.uber.org/zap"

	"github.com/thecodest22/YP_url-shortener/internal/service"
)

// shortenBatchItem элемент массива батч-запроса на сокращение URL.
type shortenBatchItem struct {
	// CorrelationID клиентский ID элемента для сопоставления с ответом.
	CorrelationID string `json:"correlation_id" validate:"required"`
	// OriginalURL исходный сокращаемый URL.
	OriginalURL string `json:"original_url" validate:"required,url"`
}

func (item *shortenBatchItem) UnmarshalJSON(data []byte) error {
	// Используем отдельный тип без методов, чтобы json.Unmarshal не вызвал этот метод рекурсивно.
	type plainBatchItem shortenBatchItem

	var decoded plainBatchItem
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	decoded.OriginalURL = strings.TrimSpace(decoded.OriginalURL)
	*item = shortenBatchItem(decoded)
	return nil
}

// Создаем объект validator.Validate. Работает потокобезопасно. Умеет разбирать структуры рефлексией, видит правила
// валидации из тега "validate". У нас простые поля, но по рекомендации разработчиков либы явно подключим
// опцию WithRequiredStructEnabled, которая включает проверку required для вложенных структур,
// а не только для указателей и простых значений.
var batchValidator = validator.New(
	validator.WithRequiredStructEnabled(),
)

// parseShortenBatchRequest разбирает и валидирует весь batch-запрос.
// Ошибки всех элементов собираются до возврата, чтобы клиент получил полный список проблем.
func parseShortenBatchRequest(r *http.Request) ([]shortenBatchItem, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}

	var items []shortenBatchItem
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, fmt.Errorf("decode JSON: %w", err)
	}

	// Т.к. мы отдаем ответ об ошибке plain-text'ом, то здесь будет одна ошибка
	// с большим сообщением о том, в каких элементах и что не так.
	if err := validateShortenBatch(items); err != nil {
		return nil, err
	}

	return items, nil
}

// validateShortenBatch валидация тела запроса батчевого сокращения URL.
func validateShortenBatch(items []shortenBatchItem) error {
	if len(items) == 0 {
		return errors.New("batch must not be empty")
	}

	// Т.к. по ТЗ мы возвращаем ошибку не в json-формате, а plain-text'ом, то придется все ошибки добавить в слайс,
	// а в конце сджойнить в одно большое сообщение.
	var messages []string
	for i, item := range items {
		err := batchValidator.Struct(item)
		if err == nil {
			continue
		}

		// validator.Struct возвращает, в основном, 2 типа ошибок.
		// InvalidValidationError - это ошибка работы с самим валидатором (передали невалидную структуру).
		// Она маловероятна, но все равно надо проверять на тип.
		// ValidationErrors - вот там как раз ошибки валидации в виде слайса []FieldError. Они нам нужны.
		var validationErrors validator.ValidationErrors
		if !errors.As(err, &validationErrors) {
			messages = append(messages, fmt.Sprintf("items[%d]: %v", i, err))
			continue
		}

		// Идем циклом по слайсу. У FieldError есть методы, которые позволяют определить, что это за поле,
		// какой именно тэг валидации сработал и т.д.
		for _, fieldErr := range validationErrors {
			// Для каждой ошибки сопоставляем имя поля. В сообщении указываем, в каком именно элементе была ошибка
			// и какой именно тэг ругается.
			// NOTE: у ValidationErrors есть метод Error, и он дает строковое представление для всего слайса. Но он
			// рассчитан на дебаггинг, а не на отдачу сообщения на фронт. И индексов там не будет.
			field := batchFieldName(fieldErr.Field())
			messages = append(messages, fmt.Sprintf("items[%d].%s: %s", i, field, fieldErr.Tag()))
		}
	}

	if len(messages) > 0 {
		return fmt.Errorf("invalid batch: %s", strings.Join(messages, "; "))
	}

	return nil
}

// batchFieldName сопоставляет имя поля в Go-структуре с именем поля в клиентском JSON'е.
func batchFieldName(field string) string {
	switch field {
	case "CorrelationID":
		return "correlation_id"
	case "OriginalURL":
		return "original_url"
	default:
		return field
	}
}

// shortenBatchResponseItem элемент тела ответа на батч-запрос сокращения URL.
type shortenBatchResponseItem struct {
	CorrelationID string `json:"correlation_id"`
	ShortURL      string `json:"short_url"`
}

func (h *handler) shortenBatch(w http.ResponseWriter, r *http.Request) {
	items, err := parseShortenBatchRequest(r)
	if err != nil {
		h.logger.Debug("bad batch shorten request", requestIDField(r), zap.NamedError("err", err))
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Сюда складываем исходные URL с сохранением порядка, как в запросе. Т.к. количество заранее известно,
	// объявляем слайс, заранее заполненный пустыми строками, и по индексу присваиваем значения.
	originals := make([]string, len(items))
	for i, item := range items {
		originals[i] = item.OriginalURL
	}

	// Выполняем бизнес-логику, ждем ошибки бизнесовой валидации.
	results, err := h.svc.ShortenBatch(r.Context(), originals)
	if err != nil {
		var validationErrors service.BatchValidationErrors
		// Если это ошибки валидации, отдаем их в том же формате, что и для транспортной валидации,
		// т.е. с указанием индекса элемента (его берем не из цикла, а из самой ошибки!), и сообщения ошибки.
		// Поле здесь не прокидываем через BatchValidationError, т.к. оно заранее известно - это original_url.
		if errors.As(err, &validationErrors) {
			messages := make([]string, len(validationErrors))
			for i, validationErr := range validationErrors {
				messages[i] = fmt.Sprintf("items[%d].original_url: %v", validationErr.Index, validationErr.Err)
			}
			message := strings.Join(messages, "; ")
			h.logger.Debug("invalid batch URLs", requestIDField(r), zap.NamedError("err", err))
			http.Error(w, message, http.StatusBadRequest)
			return
		}

		// На прочие ошибки рантайма отдаем 500.
		h.logger.Error("shorten batch failed", requestIDField(r), zap.NamedError("err", err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	// Формируем ответ - слайс фиксированной длины. Для каждого элемента берем correlation_id по порядку из слайса,
	// который пришел в запросе, и добавляем наш сокращенный URL (базовый URL + сгенеренный ID).
	response := make([]shortenBatchResponseItem, len(items))
	for i, item := range items {
		shortURL, err := url.JoinPath(h.baseURL, results[i].ShortID)
		if err != nil {
			h.logger.Error("build batch short url", requestIDField(r), zap.NamedError("err", err))
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		response[i] = shortenBatchResponseItem{
			CorrelationID: item.CorrelationID,
			ShortURL:      shortURL,
		}
	}

	body, err := json.Marshal(response)
	if err != nil {
		h.logger.Error("encode batch shorten response", requestIDField(r), zap.NamedError("err", err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if _, err := w.Write(body); err != nil {
		h.logger.Debug("write batch shorten response", requestIDField(r), zap.NamedError("err", err))
	}
}
