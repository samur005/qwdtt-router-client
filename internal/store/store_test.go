package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAtomicSaveAndPermissions(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	type doc struct{ Password string }
	if err := s.Save("secrets.json", doc{Password: "s3cret"}, true); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(s.Path("secrets.json"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("perm %o", st.Mode().Perm())
	}
	var got doc
	if err := s.Load("secrets.json", &got); err != nil {
		t.Fatal(err)
	}
	if got.Password != "s3cret" {
		t.Fatalf("got %#v", got)
	}
	// overwrite creates backup
	if err := s.Save("secrets.json", doc{Password: "other"}, true); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(filepath.Join(dir, "backups"))
	if len(ents) == 0 {
		t.Fatal("expected backup")
	}
}

