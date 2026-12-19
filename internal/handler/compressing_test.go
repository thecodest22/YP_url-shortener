package handler

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/thecodest22/YP_url-shortener/internal/testutil"
)

func TestExtractWeight(t *testing.T) {
	tests := []struct {
		name           string
		encodingParams string
		wantWeight     float64
		wantErr        testutil.ErrorCheck
	}{
		{
			name:           "positive: ordinary value",
			encodingParams: "q=0.5",
			wantWeight:     0.5,
			wantErr:        nil,
		},
		{
			name:           "positive: min boundary value: zero",
			encodingParams: "q=0",
			wantWeight:     0,
			wantErr:        nil,
		},
		{
			name:           "positive: min boundary value: zero with floating point",
			encodingParams: "q=0.0",
			wantWeight:     0,
			wantErr:        nil,
		},
		{
			name:           "positive: min boundary value: negative zero",
			encodingParams: "q=-0.0",
			wantWeight:     0,
			wantErr:        nil,
		},
		{
			name:           "positive: max boundary value",
			encodingParams: "q=1",
			wantWeight:     1,
			wantErr:        nil,
		},
		{
			name:           "positive: valid param with whitespaces",
			encodingParams: " q = 0.5  ",
			wantWeight:     0.5,
			wantErr:        nil,
		},
		{
			name:           "positive: valid param with whitespaces and semicolon",
			encodingParams: " q = 0.5 ; \t",
			wantWeight:     0.5,
			wantErr:        nil,
		},
		{
			name:           "positive: valid param with whitespaces and semicolons",
			encodingParams: "\t ;; q = 0.5",
			wantWeight:     0.5,
			wantErr:        nil,
		},
		{
			name:           "positive: extra empty params permitted",
			encodingParams: "q = 0.5;",
			wantWeight:     0.5,
			wantErr:        nil,
		},
		{
			name:           "positive: extra empty params permitted",
			encodingParams: "q = 0.5;;",
			wantWeight:     0.5,
			wantErr:        nil,
		},
		{
			name:           "negative: empty param",
			encodingParams: "",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightNotFound),
		},
		{
			name:           "negative: whitespaces only",
			encodingParams: " \t  ",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightNotFound),
		},
		{
			name:           "negative: param separators only",
			encodingParams: ";;",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightNotFound),
		},
		{
			name:           "negative: missing weight param key",
			encodingParams: "=1",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
		{
			name:           "negative: missing weight param equality",
			encodingParams: "q1",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
		{
			name:           "negative: missing weight param value",
			encodingParams: "q=",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
		{
			name:           "negative: ambiguous weight param",
			encodingParams: "q=0.5;q=1",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
		{
			name:           "negative: unsupported param",
			encodingParams: "qq=0.5",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
		{
			name:           "negative: unsupported param",
			encodingParams: "q=1;qq=0.5",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: less than 0",
			encodingParams: "q=-0.1",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: greater than 1",
			encodingParams: "q=1.1",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: NaN",
			encodingParams: "q=NaN",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: Inf",
			encodingParams: "q=inf",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: Inf",
			encodingParams: "q=-inf",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: not a number",
			encodingParams: "q=foo",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(errAlgoWeightInvalid),
		},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test #%d %s", i+1, test.name), func(t *testing.T) {
			weight, err := extractWeight(test.encodingParams)

			if test.wantErr != nil {
				test.wantErr(t, err)
				assert.Zero(t, weight)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, test.wantWeight, weight)
		})
	}
}

func TestParseAcceptEncoding(t *testing.T) {
	tests := []struct {
		name    string
		headers []string
		wantMap map[string]float64
		wantErr testutil.ErrorCheck
	}{
		{
			name: "positive: single header: encoding with no params gives weight 1",
			headers: []string{
				"gzip",
			},
			wantMap: map[string]float64{
				"gzip": 1.0,
			},
			wantErr: nil,
		},
		{
			name: "positive: single header: encoding with empty params gives weight 1",
			headers: []string{
				"gzip;",
			},
			wantMap: map[string]float64{
				"gzip": 1.0,
			},
			wantErr: nil,
		},
		{
			name: "positive: single header: encoding with valid weight params gives its value",
			headers: []string{
				"gzip; q = 0.5 ;",
			},
			wantMap: map[string]float64{
				"gzip": 0.5,
			},
			wantErr: nil,
		},
		{
			name: "positive: single header: encoding with explicit zero weight gives zero",
			headers: []string{
				"gzip; q = 0 ;",
			},
			wantMap: map[string]float64{
				"gzip": 0,
			},
			wantErr: nil,
		},
		{
			name: "positive: multiple headers: same encoding from different headers gives its max non-zero value",
			headers: []string{
				"gzip; q = 0.1 ;",
				"gzip;q=0.5;",
				"gzip;q=0.8",
			},
			wantMap: map[string]float64{
				"gzip": 0.8,
			},
			wantErr: nil,
		},
		{
			name: "positive: multiple headers: implicit weight wins as default 1",
			headers: []string{
				"gzip; q = 0.1 ;",
				"gzip",
				"gzip;q=0.5;",
				"gzip;q=0.8",
			},
			wantMap: map[string]float64{
				"gzip": 1,
			},
			wantErr: nil,
		},
		{
			name: "positive: multiple headers: explicit zero weight wins",
			headers: []string{
				"gzip; q = 0.5 ;",
				"gzip",
				"gzip;q=0;",
				"gzip;q=1",
			},
			wantMap: map[string]float64{
				"gzip": 0,
			},
			wantErr: nil,
		},
		{
			name: "positive: single header: multiple encodings and wildcard with chaotic whitespaces",
			headers: []string{
				"gzip,\tdeflate , br;q=0.8,zstd; q\t= 0.5 , *;q=0.3, identity;q=0",
			},
			wantMap: map[string]float64{
				"gzip":     1,
				"deflate":  1,
				"br":       0.8,
				"zstd":     0.5,
				"*":        0.3,
				"identity": 0,
			},
			wantErr: nil,
		},
		{
			name:    "positive: missing header gives empty map",
			headers: []string{},
			wantMap: map[string]float64{},
			wantErr: nil,
		},
		{
			name:    "negative: weight extraction error gives nil and error",
			headers: []string{"gzip, foo;bar=-1"},
			wantMap: map[string]float64{},
			wantErr: testutil.ErrorIs(errAlgoWeightInvalid),
		},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test #%d %s", i+1, test.name), func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/test-accept-encoding", nil)

			for _, header := range test.headers {
				request.Header.Add("Accept-Encoding", header)
			}

			encodings, err := parseAcceptEncoding(request)

			if test.wantErr != nil {
				test.wantErr(t, err)
				assert.Nil(t, encodings)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, test.wantMap, encodings) // Equal сравнивает мапы, игнорируя порядок ключей
		})
	}
}

func TestResponseEncodingPolicy_FromMap(t *testing.T) {
	tests := []struct {
		name         string
		encodings    map[string]float64
		wantGzip     float64
		wantIdentity float64
	}{
		{
			name: "has gzip, has identity, no wildcard",
			encodings: map[string]float64{
				"gzip":     1,
				"identity": 0.5,
			},
			wantGzip:     1,
			wantIdentity: 0.5,
		},
		{
			name: "has gzip with zero weight, has identity",
			encodings: map[string]float64{
				"gzip":     0,
				"identity": 1,
			},
			wantGzip:     0,
			wantIdentity: 1,
		},
		{
			name: "has gzip, has identity with zero weight",
			encodings: map[string]float64{
				"gzip":     1,
				"identity": 0,
			},
			wantGzip:     1,
			wantIdentity: 0,
		},
		{
			name: "has gzip and identity both with zero weight",
			encodings: map[string]float64{
				"gzip":     0,
				"identity": 0,
			},
			wantGzip:     0,
			wantIdentity: 0,
		},
		{
			name: "has gzip, no identity, no wildcard",
			encodings: map[string]float64{
				"gzip": 1,
			},
			wantGzip:     1,
			wantIdentity: 1,
		},
		{
			name: "has gzip, no identity, has wildcard",
			encodings: map[string]float64{
				"gzip": 1,
				"*":    0.3,
			},
			wantGzip:     1,
			wantIdentity: 0.3,
		},
		{
			name: "has gzip, has identity, has wildcard",
			encodings: map[string]float64{
				"gzip":     1,
				"identity": 0.5,
				"*":        0.3,
			},
			wantGzip:     1,
			wantIdentity: 0.5,
		},
		{
			name: "explicit gzip overrides wildcard",
			encodings: map[string]float64{
				"gzip": 0,
				"*":    1,
			},
			wantGzip:     0,
			wantIdentity: 1,
		},
		{
			name: "explicit identity overrides wildcard",
			encodings: map[string]float64{
				"identity": 0,
				"*":        1,
			},
			wantGzip:     1,
			wantIdentity: 0,
		},
		{
			name: "no gzip, no identity, has wildcard",
			encodings: map[string]float64{
				"*": 0.3,
			},
			wantGzip:     0.3,
			wantIdentity: 0.3,
		},
		{
			name:         "no gzip, no identity, no wildcard",
			encodings:    map[string]float64{},
			wantGzip:     0,
			wantIdentity: 1,
		},
		{
			name: "wildcard with zero weight",
			encodings: map[string]float64{
				"*": 0,
			},
			wantGzip:     0,
			wantIdentity: 0,
		},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test #%d %s", i+1, test.name), func(t *testing.T) {
			p := responseEncodingPolicy{}
			p.fromMap(test.encodings)

			assert.Equal(t, test.wantGzip, p.gzipWeight)
			assert.Equal(t, test.wantIdentity, p.identityWeight)
		})
	}
}

func TestResponseEncodingPolicy_IsAcceptable(t *testing.T) {
	tests := []struct {
		name   string
		policy responseEncodingPolicy
		want   bool
	}{
		{
			name: "gzipWeight is not zero",
			policy: responseEncodingPolicy{
				gzipWeight:     1,
				identityWeight: 0,
			},
			want: true,
		},
		{
			name: "identityWeight is not zero",
			policy: responseEncodingPolicy{
				gzipWeight:     0,
				identityWeight: 0.1,
			},
			want: true,
		},
		{
			name: "all weights are zero",
			policy: responseEncodingPolicy{
				gzipWeight:     0,
				identityWeight: 0,
			},
			want: false,
		},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test #%d %s", i+1, test.name), func(t *testing.T) {
			assert.Equal(t, test.want, test.policy.isAcceptable())
		})
	}
}

func TestChooseResponseEncoding(t *testing.T) {
	const largeBodySize = minCompressSize

	tests := []struct {
		name    string
		policy  responseEncodingPolicy
		info    responseInfo
		want    string
		wantErr testutil.ErrorCheck
	}{
		{
			name: "positive: no content response uses identity",
			policy: responseEncodingPolicy{
				gzipWeight:     1,
				identityWeight: 0,
			},
			info: responseInfo{
				statusCode:  http.StatusNoContent,
				contentType: "application/json",
				size:        largeBodySize,
			},
			want: encodingIdentity,
		},
		{
			name: "positive: not modified response uses identity",
			policy: responseEncodingPolicy{
				gzipWeight:     1,
				identityWeight: 0,
			},
			info: responseInfo{
				statusCode:  http.StatusNotModified,
				contentType: "application/json",
				size:        largeBodySize,
			},
			want: encodingIdentity,
		},
		{
			name: "positive: head request uses identity",
			policy: responseEncodingPolicy{
				gzipWeight:     1,
				identityWeight: 0,
			},
			info: responseInfo{
				method:      http.MethodHead,
				statusCode:  http.StatusOK,
				contentType: "application/json",
				size:        largeBodySize,
			},
			want: encodingIdentity,
		},
		{
			name: "positive: already encoded response is not encoded again",
			policy: responseEncodingPolicy{
				gzipWeight:     1,
				identityWeight: 1,
			},
			info: responseInfo{
				statusCode:  http.StatusOK,
				contentType: "application/json",
				size:        largeBodySize,
				hasEncoding: true,
			},
			want: encodingIdentity,
		},
		{
			name: "positive: large JSON response prefers gzip",
			policy: responseEncodingPolicy{
				gzipWeight:     1,
				identityWeight: 0.5,
			},
			info: responseInfo{
				statusCode:  http.StatusOK,
				contentType: "application/json; charset=utf-8",
				size:        largeBodySize,
			},
			want: encodingGzip,
		},
		{
			name: "positive: small response prefers identity",
			policy: responseEncodingPolicy{
				gzipWeight:     1,
				identityWeight: 1,
			},
			info: responseInfo{
				statusCode:  http.StatusOK,
				contentType: "text/plain",
				size:        minCompressSize - 1,
			},
			want: encodingIdentity,
		},
		{
			name: "positive: small response uses gzip when identity is forbidden",
			policy: responseEncodingPolicy{
				gzipWeight:     1,
				identityWeight: 0,
			},
			info: responseInfo{
				statusCode:  http.StatusOK,
				contentType: "text/plain",
				size:        minCompressSize - 1,
			},
			want: encodingGzip,
		},
		{
			name: "positive: unsupported content type uses identity",
			policy: responseEncodingPolicy{
				gzipWeight:     1,
				identityWeight: 1,
			},
			info: responseInfo{
				statusCode:  http.StatusOK,
				contentType: "image/png",
				size:        largeBodySize,
			},
			want: encodingIdentity,
		},
		{
			name: "negative: no acceptable encoding",
			policy: responseEncodingPolicy{
				gzipWeight:     1,
				identityWeight: 0,
			},
			info: responseInfo{
				statusCode:  http.StatusOK,
				contentType: "image/png",
				size:        largeBodySize,
			},
			wantErr: testutil.ErrorIs(errNoAcceptableEncoding),
		},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test #%d %s", i+1, test.name), func(t *testing.T) {
			got, err := chooseResponseEncoding(test.policy, test.info)

			if test.wantErr != nil {
				test.wantErr(t, err)
				assert.Empty(t, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestBufferedResponseWriter_WriteResponse(t *testing.T) {
	t.Run("empty response defaults to OK", func(t *testing.T) {
		w := newBufferedResponseWriter()
		assert.Equal(t, http.StatusOK, w.status())
		rec := httptest.NewRecorder()
		require.NoError(t, w.writeResponse(rec, http.MethodGet))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Body.Bytes())
	})

	t.Run("first write fixes status and subsequent writes append", func(t *testing.T) {
		w := newBufferedResponseWriter()
		_, err := w.Write([]byte("first"))
		require.NoError(t, err)
		w.WriteHeader(http.StatusCreated)
		_, err = w.Write([]byte(" second"))
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		require.NoError(t, w.writeResponse(rec, http.MethodGet))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "first second", rec.Body.String())
	})

	for _, test := range []struct {
		method string
		status int
	}{
		{http.MethodHead, http.StatusOK},
		{http.MethodGet, http.StatusNoContent},
		{http.MethodGet, http.StatusNotModified},
	} {
		t.Run(fmt.Sprintf("%s %d sends headers only", test.method, test.status), func(t *testing.T) {
			w := newBufferedResponseWriter()
			w.Header().Set("X-Test", "value")
			w.WriteHeader(test.status)
			_, err := w.Write([]byte("must not be sent"))
			require.NoError(t, err)

			rec := httptest.NewRecorder()
			require.NoError(t, w.writeResponse(rec, test.method))
			assert.Equal(t, test.status, rec.Code)
			assert.Equal(t, "value", rec.Result().Header.Get("X-Test"))
			assert.Empty(t, rec.Body.Bytes())
		})
	}
}

func TestCompressResponse(t *testing.T) {
	text := strings.Repeat("a", minCompressSize)
	encoded := string(gzipEncode(t, []byte(text)))
	tests := []struct {
		name         string
		accept       string
		contentType  string
		body         string
		alreadyGzip  bool
		wantEncoding string
	}{
		{
			name: "gzip at threshold with equal weights", accept: "gzip",
			contentType: "text/plain; charset=utf-8", body: text, wantEncoding: "gzip",
		},
		{
			name: "HTML via wildcard", accept: "*",
			contentType: "text/html", body: "<p>" + text + "</p>", wantEncoding: "gzip",
		},
		{
			name: "small JSON when identity is forbidden", accept: "gzip, identity;q=0",
			contentType: "application/json", body: `{"result":"ok"}`, wantEncoding: "gzip",
		},
		{
			name: "below threshold", accept: "gzip",
			contentType: "text/plain", body: text[:minCompressSize-1],
		},
		{
			name: "identity has higher weight", accept: "gzip;q=0.5, identity;q=1",
			contentType: "text/plain", body: text,
		},
		{
			name: "gzip explicitly forbidden", accept: "gzip;q=0, *;q=1",
			contentType: "text/plain", body: text,
		},
		{
			name: "missing Accept-Encoding", contentType: "text/plain", body: text,
		},
		{
			name: "preserve existing gzip stream", accept: "gzip, identity;q=0",
			contentType: "text/plain", body: encoded, alreadyGzip: true, wantEncoding: "gzip",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", test.contentType)
				w.Header().Set("Content-Length", strconv.Itoa(len(test.body)))
				w.Header().Set("Vary", "Origin")
				if test.alreadyGzip {
					w.Header().Set("Content-Encoding", "gzip")
				}
				w.WriteHeader(http.StatusCreated)
				_, err := io.WriteString(w, test.body)
				require.NoError(t, err)
			})
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			if test.accept != "" {
				req.Header.Set("Accept-Encoding", test.accept)
			}
			rec := httptest.NewRecorder()
			compressResponse(zap.NewNop())(next).ServeHTTP(rec, req)

			// Проверяем заголовки на момент отправки статуса, до чтения тела.
			resp := rec.Result()
			defer resp.Body.Close()
			assert.Equal(t, http.StatusCreated, resp.StatusCode)
			assert.Equal(t, test.contentType, resp.Header.Get("Content-Type"))
			require.Equal(t, test.wantEncoding, resp.Header.Get("Content-Encoding"))
			assert.Equal(t, int64(rec.Body.Len()), resp.ContentLength)
			assert.ElementsMatch(t, []string{"Origin", "Accept-Encoding"}, resp.Header.Values("Vary"))

			if test.wantEncoding == "" || test.alreadyGzip {
				assert.Equal(t, test.body, rec.Body.String())
				return
			}

			// Читаем до EOF, чтобы проверить и контрольную сумму gzip-потока.
			reader, err := gzip.NewReader(resp.Body)
			require.NoError(t, err)
			defer reader.Close()
			decoded, err := io.ReadAll(reader)
			require.NoError(t, err)
			assert.Equal(t, test.body, string(decoded))
		})
	}
}

func TestCompressResponse_Errors(t *testing.T) {
	tests := []struct {
		name      string
		accept    string
		wantCode  int
		wantCalls int
	}{
		{"invalid weight", "gzip;q=bad", http.StatusBadRequest, 0},
		{"no acceptable encoding", "gzip;q=0, identity;q=0", http.StatusNotAcceptable, 0},
		{"incompatible response type", "gzip, identity;q=0", http.StatusNotAcceptable, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("X-Test", "buffered")
				w.WriteHeader(http.StatusCreated)
				_, err := io.WriteString(w, "buffered body")
				require.NoError(t, err)
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Accept-Encoding", test.accept)
			rec := httptest.NewRecorder()
			compressResponse(zap.NewNop())(next).ServeHTTP(rec, req)

			assert.Equal(t, test.wantCalls, calls)
			assert.Equal(t, test.wantCode, rec.Code)
			assert.Empty(t, rec.Header().Get("X-Test"))
			assert.Equal(t, http.StatusText(test.wantCode)+"\n", rec.Body.String())
		})
	}
}
