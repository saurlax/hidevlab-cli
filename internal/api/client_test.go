package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func gateway(t *testing.T, token string, save func(string), h http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	c, err := New(s.URL, "sid=test", token, 5*time.Second, save)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBootstrapAndRotation(t *testing.T) {
	var saved []string
	var calls atomic.Int32
	c := gateway(t, "", func(v string) { saved = append(saved, v) }, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "sid=test" || r.Referer() != "https://hidevlab.huawei.com/" {
			t.Error("missing session headers")
		}
		n := int(calls.Add(1)) - 1
		if n > 2 {
			t.Error("unexpected call")
			return
		}
		if r.URL.Path != []string{UserInfo, "/change", "/read"}[n] || r.Method != []string{"GET", "POST", "GET"}[n] || r.Header.Get("x-csrf-token") != []string{"", "seed", "next"}[n] {
			t.Errorf("unexpected request %d", n)
		}
		if n < 2 {
			w.Header().Set("x-csrf-token", []string{"seed", "next"}[n])
		}
		fmt.Fprint(w, `{"code":200}`)
	})
	for _, r := range []Request{{Method: "POST", Path: "/change"}, {Method: "GET", Path: "/read"}} {
		if _, err := c.Call(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Join(saved, ",") != "seed,next" || calls.Load() != 3 {
		t.Fatal(saved, calls.Load())
	}
}

func TestConcurrentExpiry(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{{412, "outdated"}, {403, `{"httpCode":412}`}, {403, `{"code":412}`}} {
		t.Run(fmt.Sprint(tc.status, tc.body), func(t *testing.T) {
			const workers = 6
			var stale, fresh, refresh atomic.Int32
			arrived := make(chan struct{})
			c := gateway(t, "old", nil, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == UserInfo {
					refresh.Add(1)
					w.Header().Set("x-csrf-token", "fresh")
					fmt.Fprint(w, `{"code":200}`)
					return
				}
				b, _ := io.ReadAll(r.Body)
				if r.Method != "PUT" || string(b) != `{"value":1}` {
					t.Error("lost original request")
				}
				if r.Header.Get("x-csrf-token") == "fresh" {
					fresh.Add(1)
					fmt.Fprint(w, `{"code":200}`)
					return
				}
				if stale.Add(1) == workers {
					close(arrived)
				}
				select {
				case <-arrived:
				case <-r.Context().Done():
					return
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			})
			results := make(chan error, workers)
			for range workers {
				go func() {
					_, err := c.Call(t.Context(), Request{"PUT", "/change", map[string]int{"value": 1}})
					results <- err
				}()
			}
			for range workers {
				if err := <-results; err != nil {
					t.Fatal(err)
				}
			}
			if refresh.Load() != 1 || fresh.Load() != workers || stale.Load() != workers {
				t.Fatal("unexpected request counts", refresh.Load(), fresh.Load(), stale.Load())
			}
		})
	}
}

func TestRefreshLimit(t *testing.T) {
	for _, path := range []string{"/write", UserInfo} {
		var calls atomic.Int32
		c := gateway(t, "old", nil, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			if path != UserInfo && r.URL.Path == UserInfo {
				w.Header().Set("x-csrf-token", "next")
				fmt.Fprint(w, `{"code":200}`)
				return
			}
			w.WriteHeader(412)
		})
		_, err := c.Call(t.Context(), Request{"GET", path, nil})
		want := int32(3)
		if path == UserInfo {
			want = 1
		}
		if !errors.Is(err, expired) || calls.Load() != want {
			t.Fatal(path, err, calls.Load())
		}
	}
}

func TestSessionExpiry(t *testing.T) {
	for _, status := range []int{200, 401, 412} {
		var calls atomic.Int32
		c := gateway(t, "old", func(string) { t.Error("saved after expiry") }, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("x-csrf-token", "discard")
			w.WriteHeader(status)
			if status != 401 {
				fmt.Fprint(w, `{"code":401}`)
			}
		})
		_, err := c.Call(t.Context(), Request{"POST", "/change", nil})
		token, _ := c.state()
		if err == nil || !strings.Contains(err.Error(), "hidevlab config set-cookie") || calls.Load() != 1 || token != "old" {
			t.Fatal(err, calls.Load())
		}
	}
}

func TestTransportLimits(t *testing.T) {
	c := gateway(t, "seed", nil, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/unexpected", 307)
		case "/large":
			fmt.Fprint(w, strings.Repeat("a", maxResponse+1))
		default:
			t.Error("unexpected request")
		}
	})
	for _, path := range []string{"/redirect", "/large"} {
		if _, err := c.Call(t.Context(), Request{"GET", path, nil}); err == nil {
			t.Fatal(path)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Call(ctx, Request{"GET", "/cancel", nil}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, base := range []string{"http://example.com", "https://user:password@example.com", "ftp://localhost", "https://example.com?token=value"} {
		if ValidateBase(base) == nil {
			t.Error("accepted invalid URL")
		}
	}
}

func TestNormalizeCookie(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"HIDEVGW123456", "sessionId=HIDEVGW123456"},
		{"  HIDEVGW123456  ", "sessionId=HIDEVGW123456"},
		{"sessionId=HIDEVGW123456", "sessionId=HIDEVGW123456"},
		{"lang=zh_CN; sessionId=HIDEVGW123456", "lang=zh_CN; sessionId=HIDEVGW123456"},
		{"Cookie: sessionId=HIDEVGW123456", "sessionId=HIDEVGW123456"},
		{"cookie: HIDEVGW123456", "sessionId=HIDEVGW123456"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := NormalizeCookie(tc.in); got != tc.want {
			t.Errorf("NormalizeCookie(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
