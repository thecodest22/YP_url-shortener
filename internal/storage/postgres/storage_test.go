package postgres

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
)

func TestIsShortURLConflict(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "postgres unique violation",
			err:  &pgconn.PgError{Code: "23505", ConstraintName: "urls_short_url_key"},
			want: true,
		},
		{
			name: "wrapped postgres unique violation",
			err:  fmt.Errorf("insert failed: %w", &pgconn.PgError{Code: "23505", ConstraintName: "urls_short_url_key"}),
			want: true,
		},
		{
			name: "original URL conflict is not an ID collision",
			err:  &pgconn.PgError{Code: "23505", ConstraintName: "urls_original_url_key"},
		},
		{
			name: "other postgres error",
			err:  &pgconn.PgError{Code: "42P01"},
			want: false,
		},
		{
			name: "non postgres error",
			err:  errors.New("connection refused"),
			want: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, isShortURLConflict(test.err))
		})
	}
}
