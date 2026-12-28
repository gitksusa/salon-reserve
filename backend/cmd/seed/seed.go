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

type staffSeed struct {
	name    string
	profile *string
}

type menuSeed struct {
	name            string
	description     *string
	price           int
	durationMinutes int
}

type shopSeed struct {
	tenantSlug              string
	templateType            string
	mood                    string
	isStaffSelectionEnabled bool
	maxActiveReservations   int
	staff                   []staffSeed
	menus                   []menuSeed
}

func sp(s string) *string { return &s }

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

var baseShops = []shopSeed{
	{
		tenantSlug:              "sample-nail",
		templateType:            "trust",
		mood:                    "russet",
		isStaffSelectionEnabled: false,
		maxActiveReservations:   1,
		staff: []staffSeed{
			{name: "サンプル 花子", profile: sp("シンプルで長持ちするネイルが得意です。")},
			{name: "サンプル 葉子", profile: sp("季節のアートやカラーのご相談を承ります。")},
		},
		menus: []menuSeed{
			{name: "ワンカラー", description: sp("お好きな1色で仕上げます。"), price: 5500, durationMinutes: 60},
			{name: "グラデーション", description: sp("爪先に向けて色を重ねます。"), price: 6600, durationMinutes: 90},
			{name: "アート（10本）", description: sp("デザインを相談しながら仕上げます。"), price: 8800, durationMinutes: 120},
			{name: "ジェルオフ", description: sp("今ついているジェルを落とします。"), price: 2200, durationMinutes: 30},
			{name: "ハンドケア", description: sp("甘皮の処理と保湿を行います。"), price: 3300, durationMinutes: 30},
		},
	},
}

var extraTenant = tenantSeed{slug: "salon-b", name: "サロンB"}

var extraOwner = ownerSeed{
	name:        "オーナー2",
	email:       "owner2@example.com",
	passwordEnv: "SEED_OWNER2_PASSWORD",
	tenantSlug:  "salon-b",
}

var extraShop = shopSeed{
	tenantSlug:              "salon-b",
	templateType:            "trust",
	mood:                    "dark",
	isStaffSelectionEnabled: false,
	maxActiveReservations:   2,
	staff: []staffSeed{
		{name: "サンプル 太郎", profile: sp("丁寧な施術を心がけています。")},
	},
	menus: []menuSeed{
		{name: "カット", description: nil, price: 4400, durationMinutes: 60},
	},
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

// checkShopStateForTenant returns stateEmpty if all 4 shop tables are empty for the tenant,
// stateComplete if site_settings and booking_settings both have rows, or statePartial otherwise.
func checkShopStateForTenant(tx *sql.Tx, tenantID string) (seedState, error) {
	var s, b, st, m int
	for _, q := range []struct {
		dest  *int
		query string
	}{
		{&s, `SELECT COUNT(*) FROM tenant_site_settings WHERE tenant_id = $1`},
		{&b, `SELECT COUNT(*) FROM tenant_booking_settings WHERE tenant_id = $1`},
		{&st, `SELECT COUNT(*) FROM staff WHERE tenant_id = $1`},
		{&m, `SELECT COUNT(*) FROM menus WHERE tenant_id = $1`},
	} {
		if err := tx.QueryRow(q.query, tenantID).Scan(q.dest); err != nil {
			return statePartial, err
		}
	}
	if s == 0 && b == 0 && st == 0 && m == 0 {
		return stateEmpty, nil
	}
	if s > 0 && b > 0 {
		return stateComplete, nil
	}
	return statePartial, nil
}

// insertAccounts inserts all tenants, users, and memberships within the transaction.
// Returns a map of slug → tenant_id.
func insertAccounts(tx *sql.Tx, hashes map[string]string, tenants []tenantSeed, owners []ownerSeed) (map[string]string, error) {
	tenantIDs := make(map[string]string)
	for _, t := range tenants {
		var id string
		if err := tx.QueryRow(
			`INSERT INTO tenants (slug, name) VALUES ($1, $2) RETURNING id`, t.slug, t.name,
		).Scan(&id); err != nil {
			return nil, fmt.Errorf("insert tenant %q: %w", t.slug, err)
		}
		tenantIDs[t.slug] = id
	}

	for _, o := range owners {
		var userID string
		if err := tx.QueryRow(
			`INSERT INTO users (name, email, password) VALUES ($1, $2, $3) RETURNING id`,
			o.name, o.email, hashes[o.passwordEnv],
		).Scan(&userID); err != nil {
			return nil, fmt.Errorf("insert user %q: %w", o.email, err)
		}

		if _, err := tx.Exec(
			`INSERT INTO tenant_users (tenant_id, user_id, role) VALUES ($1, $2, 'owner')`,
			tenantIDs[o.tenantSlug], userID,
		); err != nil {
			return nil, fmt.Errorf("insert membership %q -> %q: %w", o.email, o.tenantSlug, err)
		}
	}

	return tenantIDs, nil
}

// loadTenantIDs returns a map of slug → tenant_id for the given tenants.
func loadTenantIDs(tx *sql.Tx, tenants []tenantSeed) (map[string]string, error) {
	tenantIDs := make(map[string]string)
	for _, t := range tenants {
		var id string
		if err := tx.QueryRow(
			`SELECT id FROM tenants WHERE slug = $1 AND deleted_at IS NULL`, t.slug,
		).Scan(&id); err != nil {
			return nil, fmt.Errorf("load tenant ID for %q: %w", t.slug, err)
		}
		tenantIDs[t.slug] = id
	}
	return tenantIDs, nil
}

// insertShopData inserts site settings, booking settings, staff, and menus for one tenant.
// Staff and menus use clock_timestamp() so each row gets a distinct created_at.
func insertShopData(tx *sql.Tx, tenantID string, s shopSeed) error {
	if _, err := tx.Exec(
		`INSERT INTO tenant_site_settings (tenant_id, template_type, mood) VALUES ($1, $2, $3)`,
		tenantID, s.templateType, s.mood,
	); err != nil {
		return fmt.Errorf("insert site settings for %q: %w", s.tenantSlug, err)
	}

	if _, err := tx.Exec(
		`INSERT INTO tenant_booking_settings (tenant_id, is_staff_selection_enabled, max_active_reservations)
		 VALUES ($1, $2, $3)`,
		tenantID, s.isStaffSelectionEnabled, s.maxActiveReservations,
	); err != nil {
		return fmt.Errorf("insert booking settings for %q: %w", s.tenantSlug, err)
	}

	for _, st := range s.staff {
		if _, err := tx.Exec(
			`INSERT INTO staff (tenant_id, name, profile, created_at) VALUES ($1, $2, $3, clock_timestamp())`,
			tenantID, st.name, st.profile,
		); err != nil {
			return fmt.Errorf("insert staff %q for %q: %w", st.name, s.tenantSlug, err)
		}
	}

	for _, m := range s.menus {
		if _, err := tx.Exec(
			`INSERT INTO menus (tenant_id, name, description, price, duration_minutes, created_at)
			 VALUES ($1, $2, $3, $4, $5, clock_timestamp())`,
			tenantID, m.name, m.description, m.price, m.durationMinutes,
		); err != nil {
			return fmt.Errorf("insert menu %q for %q: %w", m.name, s.tenantSlug, err)
		}
	}

	return nil
}

// run executes the seed operation. All writes happen in a single transaction.
// If the DB already contains the seed data correctly, it prints "登録済み" and returns.
// If partial or inconsistent state is detected, it returns an error without changes.
func run(db *sql.DB, passwords map[string]string, tenants []tenantSeed, owners []ownerSeed, shops []shopSeed) error {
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

	accountState, err := checkState(tx, tenants, owners)
	if err != nil {
		return fmt.Errorf("check state: %w", err)
	}

	var tenantIDs map[string]string

	switch accountState {
	case statePartial:
		return errors.New("seed state is inconsistent: partial records exist; no changes made")
	case stateEmpty:
		tenantIDs, err = insertAccounts(tx, hashes, tenants, owners)
		if err != nil {
			return err
		}
	default: // stateComplete
		tenantIDs, err = loadTenantIDs(tx, tenants)
		if err != nil {
			return fmt.Errorf("load tenant IDs: %w", err)
		}
	}

	anyInserted := false
	for _, s := range shops {
		tenantID := tenantIDs[s.tenantSlug]
		shopState, err := checkShopStateForTenant(tx, tenantID)
		if err != nil {
			return fmt.Errorf("check shop state for %q: %w", s.tenantSlug, err)
		}
		switch shopState {
		case statePartial:
			return fmt.Errorf("shop data is partially seeded for %q; no changes made", s.tenantSlug)
		case stateEmpty:
			if err := insertShopData(tx, tenantID, s); err != nil {
				return err
			}
			anyInserted = true
			// stateComplete: do nothing
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	if anyInserted {
		fmt.Println("seed complete")
	} else {
		fmt.Println("登録済み")
	}
	return nil
}
