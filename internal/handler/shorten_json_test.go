package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"github.com/thecodest22/YP_url-shortener/internal/service"
)

const shortenAPIPath = "/api/shorten"

func TestHandlerShortenJSON(t *testing.T) {
	// Запрос
	type req struct {
		contentType string
		body        string
	}
	// Задаваемые значения для возврата из Shorten
	type setShorten struct {
		retID  string
		retErr error
	}
	// Ожидаемое состояние Shorten после вызова
	type wantShorten struct {
		takeURL string
		calls   int
	}
	// Что ожидаем в респонсе от хэндлера
	type wantResp struct {
		code        int
		response    string
		contentType string
	}

	tests := []struct {
		name        string
		req         req
		setShorten  setShorten
		wantShorten wantShorten
		wantResp    wantResp
	}{
		{
			name: "positive: valid content-type and simple URL",
			req: req{
				contentType: "application/json",
				body:        `{"url":"https://google.com"}`,
			},
			setShorten: setShorten{
				retID:  "abc12345",
				retErr: nil,
			},
			wantShorten: wantShorten{
				takeURL: "https://google.com",
				calls:   1,
			},
			wantResp: wantResp{
				code:        http.StatusCreated,
				response:    `{"result":"` + baseURL + `/abc12345"}`,
				contentType: "application/json",
			},
		},
		{
			name: "positive: boundary value for body size",
			req: req{
				contentType: "application/json",
				body:        `{"url":"https://ya.ru/` + strings.Repeat("a", maxDecompressedBodyBytes-len(`{"url":"https://ya.ru/"}`)) + `"}`,
			},
			setShorten: setShorten{
				retID:  "abc12345",
				retErr: nil,
			},
			wantShorten: wantShorten{
				takeURL: "https://ya.ru/" + strings.Repeat("a", maxDecompressedBodyBytes-len(`{"url":"https://ya.ru/"}`)),
				calls:   1,
			},
			wantResp: wantResp{
				code:        http.StatusCreated,
				response:    `{"result":"` + baseURL + `/abc12345"}`,
				contentType: "application/json",
			},
		},
		{
			name: "positive: body value whitespaces trimming",
			req: req{
				contentType: "application/json",
				body:        `{"url":" \nhttps://ya.ru/\t\t"}`, // До функции сервиса должно доехать без пробелов
			},
			setShorten: setShorten{
				retID:  "abc12345",
				retErr: nil,
			},
			wantShorten: wantShorten{
				takeURL: "https://ya.ru/",
				calls:   1,
			},
			wantResp: wantResp{
				code:        http.StatusCreated,
				response:    `{"result":"` + baseURL + `/abc12345"}`,
				contentType: "application/json",
			},
		},
		{
			name: "positive: valid content-type and URL with extra path and params",
			req: req{
				contentType: "application/json",
				body:        `{"url":"https://google.com/test?foo=bar&spam=eggs"}`,
			},
			setShorten: setShorten{
				retID:  "abc12345",
				retErr: nil,
			},
			wantShorten: wantShorten{
				takeURL: "https://google.com/test?foo=bar&spam=eggs",
				calls:   1,
			},
			wantResp: wantResp{
				code:        http.StatusCreated,
				response:    `{"result":"` + baseURL + `/abc12345"}`,
				contentType: "application/json",
			},
		},
		{
			name: "negative: invalid body: empty body",
			req: req{
				contentType: "application/json",
				body:        "",
			},
			setShorten:  setShorten{},  // До него дело не дойдет
			wantShorten: wantShorten{}, // calls должно быть 0
			wantResp: wantResp{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8", // Ошибки отдаем plaintext'ом
			},
		},
		{
			name: "negative: invalid content-type: text/plain",
			req: req{
				contentType: "text/plain; charset=utf-8",
				body:        "https://google.com",
			},
			setShorten:  setShorten{},  // До него дело не дойдет
			wantShorten: wantShorten{}, // calls должно быть 0
			wantResp: wantResp{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
		},
		{
			name: "negative: invalid headers: missing content-type",
			req: req{
				body: `{"url":"https://google.com"}`,
			},
			setShorten:  setShorten{},  // До него дело не дойдет
			wantShorten: wantShorten{}, // calls должно быть 0
			wantResp: wantResp{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
		},
		{
			name: "negative: invalid body: content too large",
			req: req{
				contentType: "application/json",
				body:        `{"url":"https://ya.ru/` + strings.Repeat("a", maxDecompressedBodyBytes-len(`{"url":"https://ya.ru/"}`)+1) + `"}`,
			},
			setShorten:  setShorten{},  // До него дело не дойдет
			wantShorten: wantShorten{}, // calls должно быть 0
			wantResp: wantResp{
				code:        http.StatusBadRequest,
				response:    http.StatusText(http.StatusBadRequest) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
		},
		{
			name: "negative: invalid body: empty url",
			req: req{
				contentType: "application/json",
				body:        `{"url":" \n\t "}`,
			},
			setShorten: setShorten{
				retID:  "",
				retErr: service.ErrInvalidURL,
			},
			wantShorten: wantShorten{
				takeURL: "",
				calls:   1,
			},
			wantResp: wantResp{
				code:        http.StatusBadRequest,
				response:    "invalid url" + "\n",
				contentType: "text/plain; charset=utf-8",
			},
		},
		{
			name: "negative: invalid body: not a URL passed",
			req: req{
				contentType: "application/json",
				body:        `{"url":"foo"}`,
			},
			setShorten: setShorten{
				retID:  "",
				retErr: service.ErrInvalidURL,
			},
			wantShorten: wantShorten{
				takeURL: "foo",
				calls:   1,
			},
			wantResp: wantResp{
				code:        http.StatusBadRequest,
				response:    "invalid url\n",
				contentType: "text/plain; charset=utf-8",
			},
		},
		{
			name: "negative: invalid body: not a URL passed, wrapped error",
			req: req{
				contentType: "application/json",
				body:        `{"url":"foo"}`,
			},
			setShorten: setShorten{
				retID:  "",
				retErr: fmt.Errorf("bad url: %w", service.ErrInvalidURL),
			},
			wantShorten: wantShorten{
				takeURL: "foo",
				calls:   1,
			},
			wantResp: wantResp{
				code:        http.StatusBadRequest,
				response:    "invalid url\n",
				contentType: "text/plain; charset=utf-8",
			},
		},
		{
			name: "negative: service err: ID generation attempts exhausted",
			req: req{
				contentType: "application/json",
				body:        `{"url":"https://ya.ru"}`,
			},
			setShorten: setShorten{
				retID:  "",
				retErr: service.ErrIDGenerationExhausted,
			},
			wantShorten: wantShorten{
				takeURL: "https://ya.ru",
				calls:   1,
			},
			wantResp: wantResp{
				code:        http.StatusInternalServerError,
				response:    http.StatusText(http.StatusInternalServerError) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
		},
		{
			name: "negative: service err: ID generation attempts exhausted, wrapped error",
			req: req{
				contentType: "application/json",
				body:        `{"url":"https://ya.ru"}`,
			},
			setShorten: setShorten{
				retID:  "",
				retErr: fmt.Errorf("ID generation failed: %w", service.ErrIDGenerationExhausted),
			},
			wantShorten: wantShorten{
				takeURL: "https://ya.ru",
				calls:   1,
			},
			wantResp: wantResp{
				code:        http.StatusInternalServerError,
				response:    http.StatusText(http.StatusInternalServerError) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
		},
		{
			name: "negative: service err: unexpected error occurred",
			req: req{
				contentType: "application/json",
				body:        `{"url":"https://ya.ru"}`,
			},
			setShorten: setShorten{
				retID:  "",
				retErr: errors.New("unexpected error"),
			},
			wantShorten: wantShorten{
				takeURL: "https://ya.ru",
				calls:   1,
			},
			wantResp: wantResp{
				code:        http.StatusInternalServerError,
				response:    http.StatusText(http.StatusInternalServerError) + "\n",
				contentType: "text/plain; charset=utf-8",
			},
		},
	}

	logger := zap.NewNop() // Пустой логгер, который ничего не делает.
	cfg := Config{
		BaseURL: baseURL,
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test #%d %s", i+1, test.name), func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, shortenAPIPath, strings.NewReader(test.req.body))
			if test.req.contentType != "" {
				request.Header.Set("Content-Type", test.req.contentType)
			}

			// Настраиваем для хэндлера мок сервиса, чтобы его функция Shorten отдавала нужные значения.
			// При срабатывании хэндлера GoMock сам проверит правильность вызова, поэтому отдельно ассёртить не нужно.
			ctrl := gomock.NewController(t)  // Управляем проверками мока
			svc := NewMockURLShortener(ctrl) // Сгенеренный мок с нужным интерфейсом
			if test.wantShorten.calls > 0 {
				svc.EXPECT().
					Shorten(gomock.Any(), test.wantShorten.takeURL). // gomock.Any() разрешает любое значение контекста.
					Return(service.ShortenResult{ShortID: test.setShorten.retID, Created: test.setShorten.retErr == nil}, test.setShorten.retErr).
					Times(test.wantShorten.calls)
			}

			router, err := NewRouter(logger, svc, nil, cfg)
			require.NoError(t, err, "router init failed")

			w := httptest.NewRecorder()
			router.ServeHTTP(w, request)

			response := w.Result()
			defer response.Body.Close()

			// ------ Проверки -------
			assert.Equal(t, test.wantResp.code, response.StatusCode, "unexpected status code")
			assert.Equal(t, test.wantResp.contentType, response.Header.Get("Content-Type"), "unexpected content type")
			resBody, err := io.ReadAll(response.Body)
			assert.NoError(t, err)

			if test.wantResp.contentType == "application/json" {
				assert.JSONEq(t, test.wantResp.response, string(resBody), "unexpected response body") // JSONEq проверяет поля независимо от порядка
			} else {
				assert.Equal(t, test.wantResp.response, string(resBody), "unexpected response body")
			}
		})
	}
}

func TestIsAppJSON(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		want        bool
	}{
		{
			name:        "positive: app json simple",
			contentType: "application/json",
			want:        true,
		},
		{
			name:        "positive: app json with params",
			contentType: "application/json; charset=utf-8",
			want:        true,
		},
		{
			name:        "positive: app json case insensitive",
			contentType: "Application/JSON",
			want:        true,
		},
		{
			name:        "negative: different media type",
			contentType: "text/plain",
			want:        false,
		},
		{
			name:        "negative: different media type",
			contentType: "multipart/form-data",
			want:        false,
		},
		{
			name:        "negative: different media type",
			contentType: "application/x-www-form-urlencoded",
			want:        false,
		},
		{
			name:        "negative: missing media type",
			contentType: "",
			want:        false,
		},
		{
			name:        "negative: invalid content type params",
			contentType: "application/json; charset",
			want:        false,
		},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test #%d %s", i+1, test.name), func(t *testing.T) {
			assert.Equal(t, test.want, isAppJSON(test.contentType))
		})
	}
}
