package database

import (
	"testing"
	"testing/fstest"
)

func TestReadMigrationsSortsAndSkipsNonSQL(t *testing.T) {
	fsys := fstest.MapFS{
		"002_create_tasks.sql": {Data: []byte("SELECT 2;")},
		"001_create_users.sql": {Data: []byte("SELECT 1;")},
		"README.md":            {Data: []byte("ignore")},
	}

	got, err := readMigrations(fsys)
	if err != nil {
		t.Fatalf("readMigrations() error = %v", err)
	}
	if len(got) != 2 || got[0].Version != 1 || got[1].Version != 2 {
		t.Fatalf("migrations = %+v", got)
	}
	if got[0].Name != "create_users" || got[1].Name != "create_tasks" {
		t.Fatalf("names = %s, %s", got[0].Name, got[1].Name)
	}
	if got[0].Checksum == "" || got[0].Checksum == got[1].Checksum {
		t.Fatalf("checksums = %s %s", got[0].Checksum, got[1].Checksum)
	}
}

func TestReadMigrationsRejectsBadFiles(t *testing.T) {
	tests := []struct {
		name string
		fsys fstest.MapFS
	}{
		{
			name: "filename",
			fsys: fstest.MapFS{"create_users.sql": {Data: []byte("SELECT 1;")}},
		},
		{
			name: "version zero",
			fsys: fstest.MapFS{"000_init.sql": {Data: []byte("SELECT 1;")}},
		},
		{
			name: "duplicate version",
			fsys: fstest.MapFS{
				"001_users.sql": {Data: []byte("SELECT 1;")},
				"001_tasks.sql": {Data: []byte("SELECT 2;")},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := readMigrations(tt.fsys); err == nil {
				t.Fatal("readMigrations() error = nil")
			}
		})
	}
}

func TestCheckApplied(t *testing.T) {
	migrations := []migration{{
		Version:  1,
		Name:     "create_users",
		Checksum: "abc",
	}}

	t.Run("checksum mismatch", func(t *testing.T) {
		err := checkApplied(migrations, map[int]appliedMigration{
			1: {Version: 1, Name: "create_users", Checksum: "def"},
		})
		if err == nil {
			t.Fatal("checkApplied() error = nil")
		}
	})

	t.Run("missing file", func(t *testing.T) {
		err := checkApplied(migrations, map[int]appliedMigration{
			2: {Version: 2, Name: "gone", Checksum: "zzz"},
		})
		if err == nil {
			t.Fatal("checkApplied() error = nil")
		}
	})

	t.Run("match", func(t *testing.T) {
		err := checkApplied(migrations, map[int]appliedMigration{
			1: {Version: 1, Name: "create_users", Checksum: "abc"},
		})
		if err != nil {
			t.Fatalf("checkApplied() error = %v", err)
		}
	})
}
