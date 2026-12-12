package handler

import (
	"fmt"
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
