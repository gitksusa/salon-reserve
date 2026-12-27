package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"

	"golang.org/x/crypto/bcrypt"
)

type tenantSeed struct {
	slug string
	name string
}

type ownerSeed struct {
	name        string
	email       string
	passwordEnv string
	tenantSlug  string
}

var baseTenants = []tenantSeed{
	{slug: "sample-nail", name: "サンプルネイル"},
}

var baseOwners = []ownerSeed{
	{
		name:        "オーナー1",
		email:       "owner1@example.com",
		passwordEnv: "SEED_OWNER1_PASSWORD",
		tenantSlug:  "sample-nail",
	},
}

var extraTenant = tenantSeed{slug: "salon-b", name: "サロンB"}

var extraOwner = ownerSeed{
	name:        "オーナー2",
	email:       "owner2@example.com",
	passwordEnv: "SEED_OWNER2_PASSWORD",
	tenantSlug:  "salon-b",
}

type seedState int

const (
	stateEmpty    seedState = iota
	stateComplete seedState = iota
	statePartial  seedState = iota
)

// loadPasswords reads all seed passwords from environment variables.
// Returns an error if any required variable is missing.
func loadPasswords(owners []ownerSeed) (map[string]string, error) {
	passwords := make(map[string]string, len(owners))
	for _, o := range owners {
		pw := os.Getenv(o.passwordEnv)
		if pw == "" {
			return nil, fmt.Errorf("%s is not set", o.passwordEnv)
		}
		passwords[o.passwordEnv] = pw
	}
	return passwords, nil
}

// checkState inspects the database within a transaction and classifies current state:
//   - stateEmpty:    none of the seed-defined tenants or users exist
//   - stateComplete: all seed entities are active, with no extra owner memberships
//   - statePartial:  anything else (mixed, deleted rows, extra owners, etc.)
func checkState(tx *sql.Tx, tenants []tenantSeed, owners []ownerSeed) (seedState, error) {
	tenantIDs := make(map[string]string)
	userIDs := make(map[string]string)
	presentTenants := 0
	presentUsers := 0

	for _, t := range tenants {
		var id string
		err := tx.QueryRow(
			`SELECT id FROM tenants WHERE slug = $1 AND deleted_at IS NULL`, t.slug,
		).Scan(&id)
		if err == sql.ErrNoRows {
			var exists bool
			if e := tx.QueryRow(
				`SELECT EXISTS(SELECT 1 FROM tenants WHERE slug = $1)`, t.slug,
			).Scan(&exists); e != nil {
				return statePartial, e
			}
			if exists {
				return statePartial, fmt.Errorf("tenant %q exists but is deleted", t.slug)
			}
			tenantIDs[t.slug] = ""
		} else if err != nil {
			return statePartial, err
		} else {
			tenantIDs[t.slug] = id
			presentTenants++
		}
	}

	for _, o := range owners {
		var id string
		err := tx.QueryRow(
			`SELECT id FROM users WHERE lower(email) = lower($1) AND deleted_at IS NULL`, o.email,
		).Scan(&id)
		if err == sql.ErrNoRows {
			var exists bool
			if e := tx.QueryRow(
				`SELECT EXISTS(SELECT 1 FROM users WHERE lower(email) = lower($1))`, o.email,
			).Scan(&exists); e != nil {
				return statePartial, e
			}
			if exists {
				return statePartial, fmt.Errorf("user %q exists but is deleted", o.email)
			}
			userIDs[o.email] = ""
		} else if err != nil {
			return statePartial, err
		} else {
			userIDs[o.email] = id
			presentUsers++
		}
	}

	if presentTenants == 0 && presentUsers == 0 {
		return stateEmpty, nil
	}
	if presentTenants != len(tenants) || presentUsers != len(owners) {
		return statePartial, errors.New("partial seed state: some records exist, some do not")
	}

	// All tenants and users are present — verify memberships.
	for _, o := range owners {
		tenantID := tenantIDs[o.tenantSlug]
		userID := userIDs[o.email]

		var active bool
		if err := tx.QueryRow(
			`SELECT EXISTS(SELECT 1 FROM tenant_users
			 WHERE tenant_id = $1 AND user_id = $2 AND role = 'owner' AND deleted_at IS NULL)`,
			tenantID, userID,
		).Scan(&active); err != nil {
			return statePartial, err
		}
		if !active {
			var anyExists bool
			if err := tx.QueryRow(
				`SELECT EXISTS(SELECT 1 FROM tenant_users WHERE tenant_id = $1 AND user_id = $2)`,
				tenantID, userID,
			).Scan(&anyExists); err != nil {
				return statePartial, err
			}
			if anyExists {
				return statePartial, fmt.Errorf("membership for %q in %q exists but is not active", o.email, o.tenantSlug)
			}
			return statePartial, fmt.Errorf("membership for %q in %q is missing", o.email, o.tenantSlug)
		}
	}

	// Check for unexpected extra owner memberships in seed tenants.
	for _, t := range tenants {
		tenantID := tenantIDs[t.slug]
		var ownerCount int
		if err := tx.QueryRow(
			`SELECT COUNT(*) FROM tenant_users
			 WHERE tenant_id = $1 AND role = 'owner' AND deleted_at IS NULL`,
			tenantID,
		).Scan(&ownerCount); err != nil {
			return statePartial, err
		}
		if ownerCount != 1 {
			return statePartial, fmt.Errorf("tenant %q has %d active owner(s), expected 1", t.slug, ownerCount)
		}
	}

	return stateComplete, nil
}

// insertAll inserts all seed tenants, users, and memberships within the transaction.
func insertAll(tx *sql.Tx, hashes map[string]string, tenants []tenantSeed, owners []ownerSeed) error {
	tenantIDs := make(map[string]string)
	for _, t := range tenants {
		var id string
		if err := tx.QueryRow(
			`INSERT INTO tenants (slug, name) VALUES ($1, $2) RETURNING id`, t.slug, t.name,
		).Scan(&id); err != nil {
			return fmt.Errorf("insert tenant %q: %w", t.slug, err)
		}
		tenantIDs[t.slug] = id
	}

	for _, o := range owners {
		var userID string
		if err := tx.QueryRow(
			`INSERT INTO users (name, email, password) VALUES ($1, $2, $3) RETURNING id`,
			o.name, o.email, hashes[o.passwordEnv],
		).Scan(&userID); err != nil {
			return fmt.Errorf("insert user %q: %w", o.email, err)
		}

		if _, err := tx.Exec(
			`INSERT INTO tenant_users (tenant_id, user_id, role) VALUES ($1, $2, 'owner')`,
			tenantIDs[o.tenantSlug], userID,
		); err != nil {
			return fmt.Errorf("insert membership %q -> %q: %w", o.email, o.tenantSlug, err)
		}
	}
	return nil
}

// run executes the seed operation. All writes happen in a single transaction.
// If the DB already contains the seed data correctly, it prints "登録済み" and returns.
// If partial or inconsistent state is detected, it returns an error without changes.
func run(db *sql.DB, passwords map[string]string, tenants []tenantSeed, owners []ownerSeed) error {
	// Hash passwords before opening the transaction (bcrypt is intentionally slow).
	hashes := make(map[string]string, len(owners))
	for _, o := range owners {
		hash, err := bcrypt.GenerateFromPassword([]byte(passwords[o.passwordEnv]), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("hash password for %s: %w", o.email, err)
		}
		hashes[o.passwordEnv] = string(hash)
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	state, err := checkState(tx, tenants, owners)
	if err != nil {
		return fmt.Errorf("check state: %w", err)
	}

	switch state {
	case stateComplete:
		fmt.Println("登録済み")
		return nil
	case stateEmpty:
		if err := insertAll(tx, hashes, tenants, owners); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit: %w", err)
		}
		fmt.Println("seed complete")
		return nil
	default:
		return errors.New("seed state is inconsistent: partial records exist; no changes made")
	}
}
