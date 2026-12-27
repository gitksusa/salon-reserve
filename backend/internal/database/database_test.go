package database_test

import (
	"strings"
	"testing"

	"github.com/gitksusa/salon-reserve/backend/internal/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenHidesPassword(t *testing.T) {
	cases := []struct {
		name string
		dsn  string
	}{
		{
			name: "invalid port with double-quote in password",
			dsn:  `postgresql://salon_user:SECRET"pw@127.0.0.1:99999/salon_test?sslmode=disable`,
		},
		{
			name: "invalid port with slash in password",
			dsn:  `postgresql://salon_user:SECRET/pw@127.0.0.1:99999/salon_test?sslmode=disable`,
		},
		{
			name: "invalid port with hash in password",
			dsn:  `postgresql://salon_user:SECRET#pw@127.0.0.1:99999/salon_test?sslmode=disable`,
		},
		{
			name: "invalid port with invalid percent-encoding in password",
			dsn:  `postgresql://salon_user:SECRET%zzpw@127.0.0.1:99999/salon_test?sslmode=disable`,
		},
		{
			name: "invalid port with percent-encoded double-quote in password",
			dsn:  `postgresql://salon_user:SECRET%22pw@127.0.0.1:99999/salon_test?sslmode=disable`,
		},
		{
			name: "port 1 connection refused with percent-encoded double-quote",
			dsn:  `postgresql://salon_user:SECRET%22pw@127.0.0.1:1/salon_test?sslmode=disable`,
		},
		{
			name: "key-value DSN with double-quote in password",
			dsn:  `host=127.0.0.1 user=salon_user password='SECRET"pw dbname=salon_test`,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := database.Open(tt.dsn)
			require.Error(t, err)
			assert.False(t, strings.Contains(err.Error(), "SECRET"),
				"error message must not contain the password: %s", err.Error())
		})
	}
}
