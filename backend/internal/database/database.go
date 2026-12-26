package database

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"

	_ "github.com/lib/pq"
)

// Open opens and verifies a database connection using the given DSN.
// DSN parse errors are reported without the original message to avoid leaking credentials.
// All errors are sanitized to remove the connection string and password.
func Open(dsn string) (*sql.DB, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, errors.New("DB_DSNの形式が正しくありません")
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to connect to database: %s", sanitizeError(dsn, err))
	}
	return db, nil
}

// InitDB reads DB_DSN from the environment, opens the database, and fatals on error.
func InitDB() *sql.DB {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		log.Fatal("DB_DSN is not set")
	}
	db, err := Open(dsn)
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	fmt.Println("database connected")
	return db
}

func sanitizeError(dsn string, err error) string {
	msg := err.Error()
	msg = strings.ReplaceAll(msg, dsn, "[DSN]")
	if u, e := url.Parse(dsn); e == nil {
		if pw, ok := u.User.Password(); ok && pw != "" {
			msg = strings.ReplaceAll(msg, pw, "***")
		}
	}
	return msg
}
