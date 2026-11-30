package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store is an atomic JSON file store. Secret files are written with 0600.
type Store struct {
	mu      sync.Mutex
	root    string
	backups int
}

func New(root string) (*Store, error) {
	if root == "" {
		return nil, fmt.Errorf("data dir is required")
	}
	for _, sub := range []string{"", "state", "backups", "logs", "www"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o750); err != nil {
			return nil, err
		}
	}
	return &Store{root: root, backups: 10}, nil
}

func (s *Store) Root() string { return s.root }

func (s *Store) Path(rel string) string { return filepath.Join(s.root, rel) }

func (s *Store) Save(rel string, v any, secret bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(rel, v, secret)
}

func (s *Store) saveLocked(rel string, v any, secret bool) error {
	path := s.Path(rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	mode := os.FileMode(0o640)
	if secret {
		mode = 0o600
	}
	tmp := path + ".tmp." + strconvRand()
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	f, err := os.Open(tmp)
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = f.Sync()
	_ = f.Close()
	if _, err := os.Stat(path); err == nil {
		_ = s.backupLocked(path, rel)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Chmod(path, mode)
}

func (s *Store) Load(rel string, v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.Path(rel))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func (s *Store) Exists(rel string) bool {
	_, err := os.Stat(s.Path(rel))
	return err == nil
}

func (s *Store) backupLocked(path, rel string) error {
	dir := filepath.Join(s.root, "backups")
	base := filepath.Base(rel)
	name := fmt.Sprintf("%s.%s.json", base, time.Now().UTC().Format("20060102T150405Z"))
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var matches []os.DirEntry
	prefix := base + "."
	for _, e := range entries {
		if !e.IsDir() && len(e.Name()) >= len(prefix) && e.Name()[:len(prefix)] == prefix {
			matches = append(matches, e)
		}
	}
	if len(matches) > s.backups {
		// entries are not sorted guaranteed; drop oldest by name (timestamp)
		for i := 0; i < len(matches)-s.backups; i++ {
			_ = os.Remove(filepath.Join(dir, matches[i].Name()))
		}
	}
	return nil
}

func strconvRand() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
