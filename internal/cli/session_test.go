package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/saurlax/hidevlab-cli/internal/config"
)

func TestSavedSessionLifecycle(t *testing.T) {
	t.Setenv("HIDEVLAB_COOKIE", "")
	t.Setenv("HIDEVLAB_CSRF_TOKEN", "")
	path := filepath.Join(t.TempDir(), "session.json")
	store := config.File(path)
	if _, err := run(t, fakeStore(nil), "sid=test\n", "config", "set-cookie", "--config", path); err != nil {
		t.Fatal(err)
	}
	var attempts atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "sid=test" {
			t.Error("missing file cookie")
		}
		switch r.URL.Path {
		case "/hidevlabservice/hwaccount/getUserInfo":
			w.Header().Set("x-csrf-token", "boot")
			fmt.Fprint(w, `{"code":200}`)
		case web + "connect/id":
			if r.Method != "POST" || r.Header.Get("x-csrf-token") != "boot" {
				t.Error("incorrect start request")
			}
			attempts.Add(1)
			w.Header().Set("x-csrf-token", "rotated")
			fmt.Fprint(w, `{"code":200,"data":{"waitFlag":true,"overLimitTime":3,"exceptionDesc":"queued"}}`)
		case web + "listDevEnv":
			if r.Header.Get("x-csrf-token") != "rotated" {
				t.Error("missing saved token")
			}
			w.Header().Set("x-csrf-token", "ignore")
			fmt.Fprint(w, `{"code":401}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer s.Close()
	flags := []string{"--config", path, "--base-url", s.URL}
	out, err := run(t, fakeStore(nil), "", append(flags, "env", "start", "id")...)
	if err != nil || attempts.Load() != 1 || !strings.Contains(out, `"waitFlag": true`) || !strings.Contains(out, "queued") || !strings.Contains(out, "overLimitTime") {
		t.Fatal(out, err)
	}
	_, err = run(t, fakeStore(nil), "", append(flags, "env", "list")...)
	if err == nil || !strings.Contains(err.Error(), "config set-cookie") {
		t.Fatal(err)
	}
	if v, err := store.Get(config.CSRF); err != nil || v != "rotated" {
		t.Fatal("lost rotated token", err)
	}
	if v, err := store.Get(config.Cookie); err != nil || v != "sid=test" {
		t.Fatal("lost cookie", err)
	}
}

func TestReadOnlyOverrides(t *testing.T) {
	t.Setenv("HIDEVLAB_COOKIE", "env-cookie")
	t.Setenv("HIDEVLAB_CSRF_TOKEN", "env-token")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "sessionId=flag-cookie" || r.Header.Get("x-csrf-token") != "env-token" {
			t.Error("incorrect credential precedence")
		}
		w.Header().Set("x-csrf-token", "new-token")
		fmt.Fprint(w, `{"code":200,"data":"ok"}`)
	}))
	defer s.Close()
	out, err := run(t, fakeStore(nil), "", "account", "whoami", "--cookie", "flag-cookie", "--base-url", s.URL)
	if err != nil || out != "ok\n" {
		t.Fatal(out, err)
	}
}

func TestRejectMalformedSSHCommand(t *testing.T) {
	for _, value := range []string{"ssh -p 65536 user@host", "ssh -p 22 user@host\nProxyCommand injected", "ssh user@host"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintf(w, `{"code":200,"data":%q}`, value) }))
		out, err := run(t, fakeStore{}, "", "env", "ssh", "id", "--ssh-config", "--base-url", s.URL, "--cookie", "x", "--csrf-token", "y")
		s.Close()
		if err == nil || out != "" {
			t.Fatal("unexpected stanza", out, err)
		}
	}
}

func TestBareSessionIDNormalized(t *testing.T) {
	store := fakeStore{}
	if _, err := run(t, store, "HIDEVGW_RAW_VALUE\n", "config", "set-session"); err != nil {
		t.Fatal(err)
	}
	if got := store[config.Cookie]; got != "sessionId=HIDEVGW_RAW_VALUE" {
		t.Fatalf("saved cookie = %q, want sessionId=HIDEVGW_RAW_VALUE", got)
	}
}
