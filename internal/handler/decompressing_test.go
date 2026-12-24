package handler

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/thecodest22/YP_url-shortener/internal/testutil"
)

// gzipEncode хэлпер для сжатия байтов gzip'ом. Объявляет писателя в буфер, пишет, возвращает сжатые байты из буфера.
func gzipEncode(t *testing.T, data []byte) []byte {
	t.Helper()

	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)

	_, err := writer.Write(data)
	require.NoError(t, err)
	// Обязательно закрываем писателя до чтения!
	// Пока gzip.Writer не закрыт, часть данных остается в его внутреннем буфере,
	// а в конце файла отсутствует обязательная контрольная сумма, и тогда Reader выдаст unexpected EOF.
	require.NoError(t, writer.Close())

	return compressed.Bytes()
}

func TestParseContentEncoding(t *testing.T) {
	tests := []struct {
		name      string
		headers   []string
		supported []string
		want      []string
		wantErr   testutil.ErrorCheck
	}{
		{
			name:    "positive: missing header gives empty slice",
			headers: []string{},
			supported: []string{
				"gzip",
			},
			want:    []string{},
			wantErr: nil,
		},
		{
			name: "positive: single header: single supported encoding",
			headers: []string{
				"gzip",
			},
			supported: []string{
				"gzip",
			},
			want: []string{
				"gzip",
			},
			wantErr: nil,
		},
		{
			name: "positive: single header: multiple supported encodings with whitespaces (case-insensitive)",
			headers: []string{
				"gzip , \t GZIP",
			},
			supported: []string{
				"gzip",
			},
			want: []string{
				"gzip",
				"gzip",
			},
			wantErr: nil,
		},
		{
			name: "positive: multiple headers: multiple supported encodings in every header",
			headers: []string{
				"gzip",
				"gzip , \t gzip",
			},
			supported: []string{
				"gzip",
			},
			want: []string{
				"gzip",
				"gzip",
				"gzip",
			},
			wantErr: nil,
		},
		{
			name: "positive: multiple headers: encodings order preserved",
			headers: []string{
				"gzip, zstd",
				"br, gzip",
			},
			supported: []string{
				"gzip",
				"br",
				"zstd",
			},
			want: []string{
				"gzip",
				"zstd",
				"br",
				"gzip",
			},
			wantErr: nil,
		},
		{
			name: "negative: empty string instead of encoding",
			headers: []string{
				"",
			},
			supported: []string{
				"gzip",
			},
			want:    nil,
			wantErr: testutil.ErrorIs(errEncodingNotSupported),
		},
		{
			name: "negative: empty string instead of encoding",
			headers: []string{
				"gzip",
				"gzip,,br",
			},
			supported: []string{
				"gzip",
				"br",
			},
			want:    nil,
			wantErr: testutil.ErrorIs(errEncodingNotSupported),
		},
		{
			name: "negative: unsupported encoding",
			headers: []string{
				"gzip,br",
			},
			supported: []string{
				"gzip",
			},
			want:    nil,
			wantErr: testutil.ErrorIs(errEncodingNotSupported),
		},
		{
			name: "negative: encoding with params is regarded as unsupported encoding",
			headers: []string{
				"br,gzip;q=1",
			},
			supported: []string{
				"gzip",
				"br",
			},
			want:    nil,
			wantErr: testutil.ErrorIs(errEncodingNotSupported),
		},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test #%d %s", i+1, test.name), func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/test-content-encoding", nil)

			for _, header := range test.headers {
				request.Header.Add("Content-Encoding", header)
			}

			encodings, err := parseContentEncoding(request, test.supported)

			if test.wantErr != nil {
				test.wantErr(t, err)
				assert.Nil(t, encodings)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, test.want, encodings)
		})
	}
}

func TestBuildReaderChain(t *testing.T) {
	want := "hello, compressed request body"

	t.Run("positive: single gzip", func(t *testing.T) {
		// Получаем сжатые байты
		compressed := gzipEncode(t, []byte(want))
		// Создаем читателя сжатых байтов и оборачиваем в NopCloser. Он создает читателя с пустым методом Close.
		// Получается читатель с нужным интерфейсом, но Close ничего не делает, т.к. нам просто нечего закрывать:
		// реальное тело запроса работает с сетевым сокетом, а у нас просто объект в памяти.
		body := io.NopCloser(bytes.NewReader(compressed))

		reader, err := buildReaderChain(body, []string{"gzip"})
		require.NoError(t, err)
		t.Cleanup(func() {
			// У нашего читателя метод Close закрывает всю цепочку ридеров.
			require.NoError(t, reader.Close())
		})

		decoded, err := io.ReadAll(reader)
		require.NoError(t, err)

		assert.Equal(t, want, string(decoded))
	})

	t.Run("positive: two gzip encodings", func(t *testing.T) {
		// Кодировки применяем слева направо: исходный текст -> gzip -> gzip.
		compressed := gzipEncode(t, gzipEncode(t, []byte(want)))
		body := io.NopCloser(bytes.NewReader(compressed))

		reader, err := buildReaderChain(body, []string{"gzip", "gzip"})
		require.NoError(t, err)
		t.Cleanup(func() {
			require.NoError(t, reader.Close())
		})

		decoded, err := io.ReadAll(reader)
		require.NoError(t, err)

		assert.Equal(t, want, string(decoded))
	})

	t.Run("negative:ninvalid gzip body", func(t *testing.T) {
		// Формируем "тело" не из сжатых данных, а из простого текста.
		body := io.NopCloser(strings.NewReader("this is not gzip"))

		reader, err := buildReaderChain(body, []string{"gzip"})

		assert.Error(t, err)
		assert.Nil(t, reader)
	})
}

func TestDecompressRequest(t *testing.T) {
	const wantBody = "request body"

	tests := []struct {
		name            string
		contentEncoding string
		body            []byte
		wantStatus      int
		wantNextCalled  bool
		wantNextBody    string
	}{
		{
			name:           "positive: no content encoding",
			body:           []byte(wantBody),
			wantStatus:     http.StatusNoContent,
			wantNextCalled: true,
			wantNextBody:   wantBody,
		},
		{
			name:            "positive: supported gzip encoding",
			contentEncoding: "gzip",
			body:            gzipEncode(t, []byte(wantBody)),
			wantStatus:      http.StatusNoContent,
			wantNextCalled:  true,
			wantNextBody:    wantBody,
		},
		{
			name:            "negative: unsupported encoding",
			contentEncoding: "br",
			body:            []byte(wantBody),
			wantStatus:      http.StatusUnsupportedMediaType,
			wantNextCalled:  false,
		},
		{
			name:            "negative: invalid gzip body",
			contentEncoding: "gzip",
			body:            []byte("this is not gzip"),
			wantStatus:      http.StatusBadRequest,
			wantNextCalled:  false,
		},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test #%d %s", i+1, test.name), func(t *testing.T) {
			log := zap.NewNop()

			var gotNextBody string
			nextCalled := false

			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true

				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)

				gotNextBody = string(body)
				w.WriteHeader(http.StatusNoContent)
			})

			h := decompressRequest(log)(next)

			request := httptest.NewRequest(
				http.MethodPost,
				"/",
				bytes.NewReader(test.body),
			)

			if test.contentEncoding != "" {
				request.Header.Set(
					"Content-Encoding",
					test.contentEncoding,
				)
			}

			response := httptest.NewRecorder()

			h.ServeHTTP(response, request)

			assert.Equal(t, test.wantStatus, response.Code)
			assert.Equal(t, test.wantNextCalled, nextCalled)

			if test.wantNextCalled {
				assert.Equal(t, test.wantNextBody, gotNextBody)
			}
		})
	}
}
