package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestMissingBootstrapHeader(t *testing.T) {
	var calls atomic.Int32
	c := gateway(t, "", nil, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != UserInfo {
			t.Error("mutation sent before obtaining token")
		}
		fmt.Fprint(w, `{"code":200}`)
	})
	if _, err := c.Call(t.Context(), Request{"POST", "/write", nil}); err == nil || calls.Load() != 1 {
		t.Fatal(calls.Load(), err)
	}
}

func TestOrdinaryDenialAndTimeout(t *testing.T) {
	var calls atomic.Int32
	c := gateway(t, "cached", nil, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/slow" {
			<-r.Context().Done()
			return
		}
		w.WriteHeader(403)
		fmt.Fprint(w, `{"code":403}`)
	})
	if _, err := c.Call(t.Context(), Request{"PUT", "/denied", nil}); err == nil || calls.Load() != 1 {
		t.Fatal(calls.Load(), err)
	}
	c.http.Timeout = 50 * time.Millisecond
	if _, err := c.Call(t.Context(), Request{"GET", "/slow", nil}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
