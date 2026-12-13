package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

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
			wantErr:        testutil.ErrorIs(ErrAlgoWeightNotFound),
		},
		{
			name:           "negative: whitespaces only",
			encodingParams: " \t  ",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightNotFound),
		},
		{
			name:           "negative: param separators only",
			encodingParams: ";;",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightNotFound),
		},
		{
			name:           "negative: missing weight param key",
			encodingParams: "=1",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
		},
		{
			name:           "negative: missing weight param equality",
			encodingParams: "q1",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
		},
		{
			name:           "negative: missing weight param value",
			encodingParams: "q=",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
		},
		{
			name:           "negative: ambiguous weight param",
			encodingParams: "q=0.5;q=1",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
		},
		{
			name:           "negative: unsupported param",
			encodingParams: "qq=0.5",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
		},
		{
			name:           "negative: unsupported param",
			encodingParams: "q=1;qq=0.5",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: less than 0",
			encodingParams: "q=-0.1",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: greater than 1",
			encodingParams: "q=1.1",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: NaN",
			encodingParams: "q=NaN",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: Inf",
			encodingParams: "q=inf",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: Inf",
			encodingParams: "q=-inf",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
		},
		{
			name:           "negative: unacceptable value: not a number",
			encodingParams: "q=foo",
			wantWeight:     0,
			wantErr:        testutil.ErrorIs(ErrAlgoWeightInvalid),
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
			wantErr: testutil.ErrorIs(ErrAlgoWeightInvalid),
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
			wantErr: testutil.ErrorIs(ErrEncodingNotSupported),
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
			wantErr: testutil.ErrorIs(ErrEncodingNotSupported),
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
			wantErr: testutil.ErrorIs(ErrEncodingNotSupported),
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
			wantErr: testutil.ErrorIs(ErrEncodingNotSupported),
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
