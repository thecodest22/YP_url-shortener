package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-playground/validator/v10"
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
