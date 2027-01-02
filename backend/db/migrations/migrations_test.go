package migrations_test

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
)

func openMigrationTestDB(t *testing.T) *sql.DB {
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

func resetSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	_, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`)
	require.NoError(t, err)
}

// 000013 turns the setting on for existing and new shops. Down only restores the default.
func TestMigration_EnableStaffSelection(t *testing.T) {
	db := openMigrationTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { resetSchema(t, db) })
	resetSchema(t, db)

	upFiles, err := filepath.Glob("*.up.sql")
	require.NoError(t, err)
	sort.Strings(upFiles)

	// Apply all migrations before 000013.
	for _, f := range upFiles {
		if strings.HasPrefix(f, "000013") {
			break
		}
		content, err := os.ReadFile(f)
		require.NoError(t, err, "read %s", f)
		_, err = db.Exec(string(content))
		require.NoError(t, err, "apply %s", f)
	}

	// Insert a pre-existing tenant with booking settings (default is false before 000013).
	var tenantID string
	require.NoError(t, db.QueryRow(
		`INSERT INTO tenants (slug, name) VALUES ('migrate-test', 'Migrate Test') RETURNING id`,
	).Scan(&tenantID))
	_, err = db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, tenantID)
	require.NoError(t, err)

	// Apply 000013 up.
	up13, err := os.ReadFile("000013_enable_staff_selection.up.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(up13))
	require.NoError(t, err)

	// Existing row must now be true.
	var existingVal bool
	require.NoError(t, db.QueryRow(
		`SELECT is_staff_selection_enabled FROM tenant_booking_settings WHERE tenant_id = $1`, tenantID,
	).Scan(&existingVal))
	assert.True(t, existingVal, "existing row should be true after up migration")

	// New row also gets true as default.
	var tenant2ID string
	require.NoError(t, db.QueryRow(
		`INSERT INTO tenants (slug, name) VALUES ('migrate-test-2', 'Migrate Test 2') RETURNING id`,
	).Scan(&tenant2ID))
	_, err = db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, tenant2ID)
	require.NoError(t, err)
	var newDefault bool
	require.NoError(t, db.QueryRow(
		`SELECT is_staff_selection_enabled FROM tenant_booking_settings WHERE tenant_id = $1`, tenant2ID,
	).Scan(&newDefault))
	assert.True(t, newDefault, "new row default should be true after up migration")

	// Apply 000013 down.
	down13, err := os.ReadFile("000013_enable_staff_selection.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(down13))
	require.NoError(t, err)

	// New row gets false as default after down.
	var tenant3ID string
	require.NoError(t, db.QueryRow(
		`INSERT INTO tenants (slug, name) VALUES ('migrate-test-3', 'Migrate Test 3') RETURNING id`,
	).Scan(&tenant3ID))
	_, err = db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, tenant3ID)
	require.NoError(t, err)
	var afterDown bool
	require.NoError(t, db.QueryRow(
		`SELECT is_staff_selection_enabled FROM tenant_booking_settings WHERE tenant_id = $1`, tenant3ID,
	).Scan(&afterDown))
	assert.False(t, afterDown, "new row default should be false after down migration")

	require.NoError(t, db.QueryRow(
		`SELECT is_staff_selection_enabled FROM tenant_booking_settings WHERE tenant_id = $1`, tenantID,
	).Scan(&existingVal))
	assert.True(t, existingVal, "down migration must not change rows")
}

func TestMigration_AddRecordDrafts(t *testing.T) {
	db := openMigrationTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { resetSchema(t, db) })
	resetSchema(t, db)

	upFiles, err := filepath.Glob("*.up.sql")
	require.NoError(t, err)
	sort.Strings(upFiles)

	for _, f := range upFiles {
		if strings.HasPrefix(f, "000014") {
			break
		}
		content, err := os.ReadFile(f)
		require.NoError(t, err, "read %s", f)
		_, err = db.Exec(string(content))
		require.NoError(t, err, "apply %s", f)
	}

	up14, err := os.ReadFile("000014_add_record_drafts.up.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(up14))
	require.NoError(t, err, "000014 up")

	down14, err := os.ReadFile("000014_add_record_drafts.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(down14))
	require.NoError(t, err, "000014 down")

	_, err = db.Exec(string(up14))
	require.NoError(t, err, "000014 up again")
}

func TestMigrationsUpDown(t *testing.T) {
	db := openMigrationTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { resetSchema(t, db) })
	resetSchema(t, db)

	upFiles, err := filepath.Glob("*.up.sql")
	require.NoError(t, err)
	sort.Strings(upFiles)

	for _, f := range upFiles {
		content, err := os.ReadFile(f)
		require.NoError(t, err, "read %s", f)
		_, err = db.Exec(string(content))
		require.NoError(t, err, "apply %s", f)
	}

	downFiles, err := filepath.Glob("*.down.sql")
	require.NoError(t, err)
	sort.Sort(sort.Reverse(sort.StringSlice(downFiles)))

	for _, f := range downFiles {
		content, err := os.ReadFile(f)
		require.NoError(t, err, "read %s", f)
		_, err = db.Exec(string(content))
		require.NoError(t, err, "revert %s", f)
	}
}
