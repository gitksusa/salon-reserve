package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func openSeedTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	require.NoError(t, db.Ping())

	var dbName string
	require.NoError(t, db.QueryRow("SELECT current_database()").Scan(&dbName))
	if !strings.HasSuffix(dbName, "_test") {
		db.Close()
		t.Fatalf("refusing to modify database %q: name must end with \"_test\"", dbName)
	}
	return db
}

func applyMigrations(t *testing.T, db *sql.DB) {
	t.Helper()
	files, err := filepath.Glob("../../db/migrations/*.up.sql")
	require.NoError(t, err)
	sort.Strings(files)
	for _, f := range files {
		content, err := os.ReadFile(f)
		require.NoError(t, err, "read %s", f)
		_, err = db.Exec(string(content))
		require.NoError(t, err, "exec %s", f)
	}
}

func cleanDB(t *testing.T, db *sql.DB) {
	t.Helper()
	var dbName string
	require.NoError(t, db.QueryRow("SELECT current_database()").Scan(&dbName))
	if !strings.HasSuffix(dbName, "_test") {
		t.Fatalf("refusing to drop schema in database %q: name must end with \"_test\"", dbName)
	}
	_, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`)
	require.NoError(t, err)
}

func countRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&n))
	return n
}

func testPasswords() map[string]string {
	return map[string]string{
		"SEED_OWNER1_PASSWORD": "password-owner-1",
	}
}

func testPasswordsBoth() map[string]string {
	return map[string]string{
		"SEED_OWNER1_PASSWORD": "password-owner-1",
		"SEED_OWNER2_PASSWORD": "password-owner-2",
	}
}

// TestSeedEmptyDB verifies a fresh DB seeds successfully (sample-nail + owner1 only),
// and a second run prints "登録済み" without adding rows.
func TestSeedEmptyDB(t *testing.T) {
	db := openSeedTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanDB(t, db) })
	cleanDB(t, db)
	applyMigrations(t, db)

	pw := testPasswords()

	require.NoError(t, run(db, pw, baseTenants, baseOwners, baseShops))
	assert.Equal(t, 1, countRows(t, db, "tenants"))
	assert.Equal(t, 1, countRows(t, db, "users"))
	assert.Equal(t, 1, countRows(t, db, "tenant_users"))
	assert.Equal(t, 1, countRows(t, db, "tenant_site_settings"))
	assert.Equal(t, 1, countRows(t, db, "tenant_booking_settings"))
	assert.Equal(t, 2, countRows(t, db, "staff"))
	assert.Equal(t, 5, countRows(t, db, "menus"))

	var maxRes int
	require.NoError(t, db.QueryRow(
		`SELECT tbs.max_active_reservations FROM tenant_booking_settings tbs
		 JOIN tenants t ON t.id = tbs.tenant_id WHERE t.slug = 'sample-nail'`,
	).Scan(&maxRes))
	assert.Equal(t, 1, maxRes)

	// Verify staff names in insertion order.
	staffRows, err := db.Query(
		`SELECT s.name FROM staff s
		 JOIN tenants t ON t.id = s.tenant_id
		 WHERE t.slug = 'sample-nail' ORDER BY s.created_at, s.id`,
	)
	require.NoError(t, err)
	defer staffRows.Close()
	var staffNames []string
	for staffRows.Next() {
		var n string
		require.NoError(t, staffRows.Scan(&n))
		staffNames = append(staffNames, n)
	}
	require.NoError(t, staffRows.Err())
	assert.Equal(t, []string{"サンプル 花子", "サンプル 葉子"}, staffNames)

	// Verify menu names in insertion order.
	menuRows, err := db.Query(
		`SELECT m.name FROM menus m
		 JOIN tenants t ON t.id = m.tenant_id
		 WHERE t.slug = 'sample-nail' ORDER BY m.created_at, m.id`,
	)
	require.NoError(t, err)
	defer menuRows.Close()
	var menuNames []string
	for menuRows.Next() {
		var n string
		require.NoError(t, menuRows.Scan(&n))
		menuNames = append(menuNames, n)
	}
	require.NoError(t, menuRows.Err())
	assert.Equal(t, []string{"ワンカラー", "グラデーション", "アート（10本）", "ジェルオフ", "ハンドケア"}, menuNames)

	// Second run: should print "登録済み" and not add rows.
	require.NoError(t, run(db, pw, baseTenants, baseOwners, baseShops))
	assert.Equal(t, 1, countRows(t, db, "tenants"))
	assert.Equal(t, 1, countRows(t, db, "users"))
	assert.Equal(t, 1, countRows(t, db, "tenant_users"))
	assert.Equal(t, 1, countRows(t, db, "tenant_site_settings"))
	assert.Equal(t, 2, countRows(t, db, "staff"))
	assert.Equal(t, 5, countRows(t, db, "menus"))
}

// TestSeedEmptyDBWithSecond verifies seeding with both tenants succeeds,
// and a second run prints "登録済み" without adding rows.
func TestSeedEmptyDBWithSecond(t *testing.T) {
	db := openSeedTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanDB(t, db) })
	cleanDB(t, db)
	applyMigrations(t, db)

	tenants := append(baseTenants, extraTenant)
	owners := append(baseOwners, extraOwner)
	shops := append(baseShops, extraShop)
	pw := testPasswordsBoth()

	require.NoError(t, run(db, pw, tenants, owners, shops))
	assert.Equal(t, 2, countRows(t, db, "tenants"))
	assert.Equal(t, 2, countRows(t, db, "users"))
	assert.Equal(t, 2, countRows(t, db, "tenant_users"))
	assert.Equal(t, 2, countRows(t, db, "tenant_site_settings"))
	assert.Equal(t, 2, countRows(t, db, "tenant_booking_settings"))

	// Second run: should print "登録済み" and not add rows.
	require.NoError(t, run(db, pw, tenants, owners, shops))
	assert.Equal(t, 2, countRows(t, db, "tenants"))
	assert.Equal(t, 2, countRows(t, db, "users"))
	assert.Equal(t, 2, countRows(t, db, "tenant_users"))
}

// TestSeedMissingPassword verifies loadPasswords fails before any DB writes
// when SEED_OWNER1_PASSWORD is missing.
func TestSeedMissingPassword(t *testing.T) {
	db := openSeedTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanDB(t, db) })
	cleanDB(t, db)
	applyMigrations(t, db)

	t.Setenv("SEED_OWNER1_PASSWORD", "") // explicitly unset

	_, err := loadPasswords(baseOwners)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SEED_OWNER1_PASSWORD")

	// loadPasswords failed before run() was called: nothing in DB.
	assert.Equal(t, 0, countRows(t, db, "tenants"))
	assert.Equal(t, 0, countRows(t, db, "users"))
	assert.Equal(t, 0, countRows(t, db, "tenant_users"))
}

// TestSeedMissingSecondPassword verifies loadPasswords fails when SEED_OWNER2_PASSWORD
// is missing but -with-second-tenant mode is requested.
func TestSeedMissingSecondPassword(t *testing.T) {
	db := openSeedTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanDB(t, db) })
	cleanDB(t, db)
	applyMigrations(t, db)

	t.Setenv("SEED_OWNER1_PASSWORD", "password-owner-1")
	t.Setenv("SEED_OWNER2_PASSWORD", "") // explicitly unset

	owners := append(baseOwners, extraOwner)
	_, err := loadPasswords(owners)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SEED_OWNER2_PASSWORD")

	// loadPasswords failed before run() was called: nothing in DB.
	assert.Equal(t, 0, countRows(t, db, "tenants"))
	assert.Equal(t, 0, countRows(t, db, "users"))
	assert.Equal(t, 0, countRows(t, db, "tenant_users"))
}

// TestSeedExtraOwner verifies that run() fails and makes no changes
// when sample-nail already has an extra active owner membership.
func TestSeedExtraOwner(t *testing.T) {
	db := openSeedTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanDB(t, db) })
	cleanDB(t, db)
	applyMigrations(t, db)

	// Seed the DB normally first.
	require.NoError(t, run(db, testPasswords(), baseTenants, baseOwners, baseShops))

	// Add an extra owner to sample-nail.
	var tenantID string
	require.NoError(t, db.QueryRow(`SELECT id FROM tenants WHERE slug = 'sample-nail'`).Scan(&tenantID))
	var extraUserID string
	require.NoError(t, db.QueryRow(
		`INSERT INTO users (name, email, password) VALUES ('余分オーナー', 'extra@example.com', 'x') RETURNING id`,
	).Scan(&extraUserID))
	_, err := db.Exec(
		`INSERT INTO tenant_users (tenant_id, user_id, role) VALUES ($1, $2, 'owner')`,
		tenantID, extraUserID,
	)
	require.NoError(t, err)

	beforeCount := countRows(t, db, "tenant_users")

	err = run(db, testPasswords(), baseTenants, baseOwners, baseShops)
	require.Error(t, err)
	assert.Equal(t, beforeCount, countRows(t, db, "tenant_users"))
}

// TestSeedDeletedMembership verifies that run() returns an error (not "登録済み")
// when a seed membership is soft-deleted.
func TestSeedDeletedMembership(t *testing.T) {
	db := openSeedTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanDB(t, db) })
	cleanDB(t, db)
	applyMigrations(t, db)

	// Seed the DB normally first.
	require.NoError(t, run(db, testPasswords(), baseTenants, baseOwners, baseShops))

	// Soft-delete the owner1 → sample-nail membership.
	_, err := db.Exec(`
		UPDATE tenant_users SET deleted_at = now()
		WHERE user_id = (SELECT id FROM users WHERE lower(email) = 'owner1@example.com')
	`)
	require.NoError(t, err)

	err = run(db, testPasswords(), baseTenants, baseOwners, baseShops)
	require.Error(t, err)
}

// TestSeedAccountsOnly verifies that run() succeeds when accounts exist but shop data is missing,
// adds shop data, and does not change the existing password hash.
func TestSeedAccountsOnly(t *testing.T) {
	db := openSeedTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanDB(t, db) })
	cleanDB(t, db)
	applyMigrations(t, db)

	// Insert accounts directly without shop data.
	pw := testPasswords()
	hash, err := bcrypt.GenerateFromPassword([]byte(pw["SEED_OWNER1_PASSWORD"]), bcrypt.DefaultCost)
	require.NoError(t, err)

	tx, err := db.Begin()
	require.NoError(t, err)
	var tenantID string
	require.NoError(t, tx.QueryRow(
		`INSERT INTO tenants (slug, name) VALUES ('sample-nail', 'サンプルネイル') RETURNING id`,
	).Scan(&tenantID))
	var userID string
	require.NoError(t, tx.QueryRow(
		`INSERT INTO users (name, email, password) VALUES ('オーナー1', 'owner1@example.com', $1) RETURNING id`,
		string(hash),
	).Scan(&userID))
	_, err = tx.Exec(
		`INSERT INTO tenant_users (tenant_id, user_id, role) VALUES ($1, $2, 'owner')`,
		tenantID, userID,
	)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())

	// run() should succeed: accounts exist, shop data is empty → insert shop data.
	require.NoError(t, run(db, pw, baseTenants, baseOwners, baseShops))

	// Shop data should now exist.
	assert.Equal(t, 1, countRows(t, db, "tenant_site_settings"))
	assert.Equal(t, 1, countRows(t, db, "tenant_booking_settings"))
	assert.Equal(t, 2, countRows(t, db, "staff"))
	assert.Equal(t, 5, countRows(t, db, "menus"))

	// Password hash must not have changed.
	var savedHash string
	require.NoError(t, db.QueryRow(
		`SELECT password FROM users WHERE lower(email) = 'owner1@example.com'`,
	).Scan(&savedHash))
	assert.Equal(t, string(hash), savedHash)
}

// TestSeedPriceUnchanged verifies that menu prices in DB match the seed data,
// and a second run does not overwrite them.
func TestSeedPriceUnchanged(t *testing.T) {
	db := openSeedTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanDB(t, db) })
	cleanDB(t, db)
	applyMigrations(t, db)

	require.NoError(t, run(db, testPasswords(), baseTenants, baseOwners, baseShops))

	// Change a price manually.
	_, err := db.Exec(
		`UPDATE menus SET price = 9999
		 WHERE tenant_id = (SELECT id FROM tenants WHERE slug = 'sample-nail')
		 AND name = 'ワンカラー'`,
	)
	require.NoError(t, err)

	// Second run must not overwrite the changed price.
	require.NoError(t, run(db, testPasswords(), baseTenants, baseOwners, baseShops))

	var price int
	require.NoError(t, db.QueryRow(
		`SELECT m.price FROM menus m
		 JOIN tenants t ON t.id = m.tenant_id
		 WHERE t.slug = 'sample-nail' AND m.name = 'ワンカラー'`,
	).Scan(&price))
	assert.Equal(t, 9999, price)
}

// TestSeedPartialSiteOnly verifies that run() errors and makes no changes
// when only site_settings exists (booking_settings is missing).
func TestSeedPartialSiteOnly(t *testing.T) {
	db := openSeedTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanDB(t, db) })
	cleanDB(t, db)
	applyMigrations(t, db)

	// Seed accounts and site_settings only.
	require.NoError(t, run(db, testPasswords(), baseTenants, baseOwners, baseShops))

	// Remove booking_settings to simulate partial state.
	_, err := db.Exec(
		`DELETE FROM tenant_booking_settings WHERE tenant_id = (SELECT id FROM tenants WHERE slug = 'sample-nail')`,
	)
	require.NoError(t, err)

	beforeStaff := countRows(t, db, "staff")
	beforeMenus := countRows(t, db, "menus")

	err = run(db, testPasswords(), baseTenants, baseOwners, baseShops)
	require.Error(t, err)

	// Nothing changed.
	assert.Equal(t, beforeStaff, countRows(t, db, "staff"))
	assert.Equal(t, beforeMenus, countRows(t, db, "menus"))
}
