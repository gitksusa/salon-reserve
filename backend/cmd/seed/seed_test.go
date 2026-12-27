package main

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	files := []string{
		"../../db/migrations/000001_create_tenants.up.sql",
		"../../db/migrations/000002_create_users.up.sql",
		"../../db/migrations/000003_create_tenant_users.up.sql",
	}
	for _, f := range files {
		content, err := os.ReadFile(f)
		require.NoError(t, err, "read %s", f)
		_, err = db.Exec(string(content))
		require.NoError(t, err, "exec %s", f)
	}
}

func cleanDB(t *testing.T, db *sql.DB) {
	t.Helper()
	_, err := db.Exec(`
		DROP TABLE IF EXISTS tenant_users;
		DROP TABLE IF EXISTS users;
		DROP TABLE IF EXISTS tenants;
	`)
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

	require.NoError(t, run(db, pw, baseTenants, baseOwners))
	assert.Equal(t, 1, countRows(t, db, "tenants"))
	assert.Equal(t, 1, countRows(t, db, "users"))
	assert.Equal(t, 1, countRows(t, db, "tenant_users"))

	// Second run: should print "登録済み" and not add rows.
	require.NoError(t, run(db, pw, baseTenants, baseOwners))
	assert.Equal(t, 1, countRows(t, db, "tenants"))
	assert.Equal(t, 1, countRows(t, db, "users"))
	assert.Equal(t, 1, countRows(t, db, "tenant_users"))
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
	pw := testPasswordsBoth()

	require.NoError(t, run(db, pw, tenants, owners))
	assert.Equal(t, 2, countRows(t, db, "tenants"))
	assert.Equal(t, 2, countRows(t, db, "users"))
	assert.Equal(t, 2, countRows(t, db, "tenant_users"))

	// Second run: should print "登録済み" and not add rows.
	require.NoError(t, run(db, pw, tenants, owners))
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
	require.NoError(t, run(db, testPasswords(), baseTenants, baseOwners))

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

	err = run(db, testPasswords(), baseTenants, baseOwners)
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
	require.NoError(t, run(db, testPasswords(), baseTenants, baseOwners))

	// Soft-delete the owner1 → sample-nail membership.
	_, err := db.Exec(`
		UPDATE tenant_users SET deleted_at = now()
		WHERE user_id = (SELECT id FROM users WHERE lower(email) = 'owner1@example.com')
	`)
	require.NoError(t, err)

	err = run(db, testPasswords(), baseTenants, baseOwners)
	require.Error(t, err)
}
