package database

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"github.com/lib/pq"
)

// Open opens and verifies a database connection using the given DSN.
// DSN parse errors and connection errors are reported without leaking credentials.
func Open(dsn string) (*sql.DB, error) {
	connector, err := pq.NewConnector(dsn)
	if err != nil {
		return nil, errors.New("DB_DSNの形式が正しくありません")
	}
	db := sql.OpenDB(connector)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("DBに接続できません: %s", describeError(err))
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
	// Session pooler limit: 15 connections total.
	// Up to 2 replicas × 3 = 6 connections during normal operation;
	// 12 during a rolling deploy; the rest for migrations and seed.
	db.SetMaxOpenConns(3)
	db.SetMaxIdleConns(3)
	db.SetConnMaxIdleTime(5 * time.Minute)
	fmt.Println("database connected")
	return db
}

func describeError(err error) string {
	var pqErr *pq.Error
	var dnsErr *net.DNSError
	var certErr *tls.CertificateVerificationError
	var netErr net.Error
	switch {
	case errors.As(err, &pqErr):
		return fmt.Sprintf("SQLSTATE %s: %s", pqErr.Code, pqErr.Message)
	case errors.Is(err, pq.ErrSSLNotSupported):
		return "サーバーがTLSに対応していません"
	case errors.As(err, &dnsErr):
		return "ホスト名が見つかりません"
	case errors.As(err, &certErr):
		return "サーバー証明書を確認できません"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "時間内に応答がありません"
	case errors.As(err, &netErr):
		return "接続を拒否されたか、切断されました"
	default:
		return fmt.Sprintf("詳細を伏せたエラー (%T)", err)
	}
}
