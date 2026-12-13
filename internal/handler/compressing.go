package handler

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

const defaultAlgoWeight = 1.0

var supportedEncodings = []string{"gzip"}

var (
	ErrAlgoWeightNotFound   = errors.New("algorithm weight not found")
	ErrAlgoWeightInvalid    = errors.New("algorithm weight invalid")
	ErrEncodingNotSupported = errors.New("encoding not supported")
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
