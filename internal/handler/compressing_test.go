package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
			wantErr: testutil.ErrorIs(ErrNoAcceptableEncoding),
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
