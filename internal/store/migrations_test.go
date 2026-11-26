package store

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"testing"
)

// releasedMigrations pins every migration that has run on a real database.
//
// goose records a migration as done and never runs it again, so editing one of
// these files does nothing to existing databases: they keep the old shape
// while the code expects the new one, and the app fails with "no such table".
// That happened once, before the schema was squashed into a single file. This
// test makes an edit to a released file fail the build instead of a user's
// database.
//
// The app is still in development, so 00001 has been rewritten in place and is
// the only migration. When a released build has run it, stop editing it and add
// a new numbered migration instead, then pin both here.
var releasedMigrations = map[string]string{
	"00001_initial_schema.sql": "94621b6039255a52b2bf7ca0f417e8a99f4d1dc41d6f2f56fb7db11033aa9553",
}

func TestReleasedMigrationsAreUnchanged(t *testing.T) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		seen[name] = true
		want, released := releasedMigrations[name]
		if !released {
			t.Errorf("%s is not pinned: once it has run on a real database, add its hash to releasedMigrations", name)
			continue
		}
		data, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s has changed since it was released (sha256 %s, pinned %s)",
				name, got, want)
		}
	}
	for name := range releasedMigrations {
		if !seen[name] {
			t.Errorf("released migration %s is missing", name)
		}
	}
}
