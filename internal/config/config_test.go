package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/zalando/go-keyring"
)

func exercise(t *testing.T, s Store) {
	t.Helper()
	for _, key := range []string{Cookie, CSRF} {
		v, err := s.Get(key)
		if v != "" || err != nil {
			t.Fatal("initial state", err)
		}
	}
	for _, pair := range [][2]string{{Cookie, "cookie"}, {CSRF, "old"}, {CSRF, "fresh"}, {CSRF, ""}} {
		if err := s.Set(pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
		v, err := s.Get(pair[0])
		if err != nil || v != pair[1] {
			t.Fatal("credential not updated", err)
		}
	}
	if v, err := s.Get(Cookie); v != "cookie" || err != nil {
		t.Fatal("cookie changed", err)
	}
}

func TestSystemStore(t *testing.T) { keyring.MockInit(); exercise(t, SystemStore{}) }

func TestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	exercise(t, File(path))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := File(path).Set(CSRF, "new"); err == nil {
		t.Fatal("replaced corrupt config")
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "invalid" {
		t.Fatal("unexpected file contents")
	}
}
