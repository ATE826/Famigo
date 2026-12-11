package database

import (
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestMigrateIsIdempotent(t *testing.T) {
	dsn := os.Getenv("FAMIGO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires an isolated FAMIGO_TEST_DATABASE_URL")
	}
	ctx := t.Context()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := Connect(ctx, dsn, log)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(db)
	names, err := migrationNames(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, name := range names {
		sql, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(string(sql)) != "" {
			want = append(want, strings.TrimSuffix(name, ".sql"))
		}
	}
	apply := func() []schemaMigration {
		t.Helper()
		if err := Migrate(ctx, db, log); err != nil {
			t.Fatal(err)
		}
		var rows []schemaMigration
		if err := db.Order("version").Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		return rows
	}
	first := apply()
	var got []string
	for _, row := range first {
		got = append(got, row.Version)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("applied versions = %v, want %v", got, want)
	}
	if again := apply(); !slices.Equal(first, again) {
		t.Fatalf("migration ledger changed on second run: %v -> %v", first, again)
	}
}

func TestMigrationNamesSorted(t *testing.T) {
	files := fstest.MapFS{
		"migrations/0002_b.sql": {Data: []byte("")},
		"migrations/0001_a.sql": {Data: []byte("")},
		"migrations/readme.txt": {Data: []byte("")},
		"migrations/0010_c.sql": {Data: []byte("")},
	}
	names, err := migrationNames(files)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"0001_a.sql", "0002_b.sql", "0010_c.sql"}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names = %v, want %v", names, want)
		}
	}
}

func TestEmbeddedMigrationsExist(t *testing.T) {
	names, err := migrationNames(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 || names[0] != "0001_create_users.sql" {
		t.Fatalf("первая миграция должна быть 0001_create_users.sql, есть: %v", names)
	}
}
