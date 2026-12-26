package main

import (
	"log"
	"os"

	"github.com/gitksusa/salon-reserve/backend/internal/database"
)

func main() {
	passwords, err := loadPasswords()
	if err != nil {
		log.Fatal(err)
	}

	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		log.Fatal("DB_DSN is not set")
	}

	db, err := database.Open(dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := run(db, passwords); err != nil {
		log.Fatal(err)
	}
}
