package migrations_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	_ "github.com/lib/pq"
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
