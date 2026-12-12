package handler

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

const defaultAlgoWeight = 1.0

var (
	ErrAlgoWeightNotFound = errors.New("algorithm weight not found")
	ErrAlgoWeightInvalid  = errors.New("algorithm weight invalid")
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
