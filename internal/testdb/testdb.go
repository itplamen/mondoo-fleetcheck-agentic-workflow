// Package testdb gives integration tests a migrated, empty Postgres database.
package testdb

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mondoo-community/fleetcheck/internal/store"
)

// EnvURL is the environment variable with the URL of the test database.
const EnvURL = "FLEETCHECK_TEST_DATABASE_URL"

// Open skips the test when EnvURL is not set. Otherwise it opens the test
// database, runs store.Migrate with the migrations folder of the repo root,
// and empties all tables. The store closes when the test ends.
func Open(t testing.TB) *store.Store {
	t.Helper()

	dsn := os.Getenv(EnvURL)
	if dsn == "" {
		t.Skipf("%s is not set: skip integration test", EnvURL)
	}

	ctx := context.Background()
	s, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	if err := s.Migrate(ctx, filepath.Join(repoRoot(t), "migrations")); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	truncateAll(t, s)
	return s
}

// Exec runs one SQL statement and stops the test if it fails.
func Exec(t testing.TB, s *store.Store, query string, args ...any) {
	t.Helper()
	if _, err := s.DB.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

// InsertSpaces inserts one spaces row for each id. The name is the id.
func InsertSpaces(t testing.TB, s *store.Store, ids ...string) {
	t.Helper()
	for _, id := range ids {
		Exec(t, s, `INSERT INTO spaces (id, name) VALUES ($1, $1)`, id)
	}
}

// repoRoot finds the folder that contains go.mod, from the working directory up.
func repoRoot(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found above the working directory")
		}
		dir = parent
	}
}

// truncateAll empties every table of the public schema.
func truncateAll(t testing.TB, s *store.Store) {
	t.Helper()
	ctx := context.Background()
	rows, err := s.DB.QueryContext(ctx, `SELECT tablename FROM pg_tables WHERE schemaname = 'public'`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			t.Fatalf("scan table name: %v", err)
		}
		tables = append(tables, `"`+strings.ReplaceAll(name, `"`, `""`)+`"`)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatalf("iterate tables: %v", err)
	}
	rows.Close()
	if len(tables) == 0 {
		return
	}
	if _, err := s.DB.ExecContext(ctx, "TRUNCATE TABLE "+strings.Join(tables, ", ")+" RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
}
