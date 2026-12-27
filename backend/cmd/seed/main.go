package main

import (
	"flag"
	"log"
	"os"

	"github.com/gitksusa/salon-reserve/backend/internal/database"
)

func main() {
	withSecond := flag.Bool("with-second-tenant", false, "also register salon-b and owner 2")
	flag.Parse()

	tenants := baseTenants
	owners := baseOwners
	if *withSecond {
		tenants = append(baseTenants, extraTenant)
		owners = append(baseOwners, extraOwner)
	}

	passwords, err := loadPasswords(owners)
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

	if err := run(db, passwords, tenants, owners); err != nil {
		log.Fatal(err)
	}
}
