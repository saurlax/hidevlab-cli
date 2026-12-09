package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const maxResponse = 8 << 20

var expired = errors.New("CSRF token expired")
var sessionExpired = errors.New("session expired; update your session cookie with hidevlab config set-cookie")

func ValidateBase(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") {
		return errors.New("invalid base URL")
	}
	if u.Scheme == "https" || (u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())) {
		return nil
	}
	return errors.New("base URL requires HTTPS except on loopback")
}

type flight struct {
	done chan struct{}
	err  error
}

type Client struct {
	base, cookie string
	http         *http.Client
	save         func(string)
	mu           sync.Mutex
	token        string
	generation   uint64
	pending      *flight
}

func NormalizeCookie(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if len(s) >= len("cookie:") && strings.EqualFold(s[:len("cookie:")], "cookie:") {
		s = strings.TrimSpace(s[len("cookie:"):])
	}
	if s != "" && !strings.Contains(s, "=") {
		return "sessionId=" + s
	}
	return s
}

func New(base, cookie, token string, timeout time.Duration, save func(string)) (*Client, error) {
	if err := ValidateBase(base); err != nil {
		return nil, err
	}
	if timeout <= 0 {
		return nil, errors.New("timeout must be positive")
	}
	return &Client{base: strings.TrimRight(base, "/"), cookie: NormalizeCookie(cookie), token: token, save: save, http: &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) state() (string, uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token, c.generation
}

func (c *Client) Call(ctx context.Context, r Request) (*Response, error) {
	var body []byte
	if r.Body != nil {
		var err error
		body, err = json.Marshal(r.Body)
		if err != nil {
			return nil, err
		}
	}
	token, gen := c.state()
	if token == "" && (r.Method == "POST" || r.Method == "PUT" || r.Method == "DELETE") {
		if err := c.refresh(ctx, gen); err != nil {
			return nil, err
		}
		token, gen = c.state()
	}
	res, err := c.send(ctx, r, body, token)
	if !errors.Is(err, expired) || r.Path == UserInfo {
		return res, err
	}
	if err := c.refresh(ctx, gen); err != nil {
		return nil, err
	}
	token, _ = c.state()
	return c.send(ctx, r, body, token)
}

func (c *Client) refresh(ctx context.Context, generation uint64) error {
	c.mu.Lock()
	if c.generation != generation {
		c.mu.Unlock()
		return nil
	}
	if f := c.pending; f != nil {
		c.mu.Unlock()
		select {
		case <-f.done:
			return f.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f := &flight{done: make(chan struct{})}
	c.pending = f
	token := c.token
	c.mu.Unlock()
	response, err := c.send(ctx, Request{Method: "GET", Path: UserInfo}, nil, token)
	if err == nil && !response.receivedToken {
		err = errors.New("gateway omitted the CSRF token during refresh")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		c.generation++
	}
	f.err = err
	c.pending = nil
	close(f.done)
	return err
}

func (c *Client) send(ctx context.Context, r Request, body []byte, token string) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, r.Method, c.base+r.Path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", c.cookie)
	req.Header.Set("Referer", "https://hidevlab.huawei.com/")
	if token != "" {
		req.Header.Set("x-csrf-token", token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 {
		return nil, sessionExpired
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxResponse {
		return nil, errors.New("response exceeds size limit")
	}
	result := Response{Raw: b}
	parseErr := json.Unmarshal(b, &result)
	if result.Code == 401 {
		return nil, sessionExpired
	}
	rotated := resp.Header.Get("x-csrf-token")
	if rotated != "" {
		result.receivedToken = true
		c.mu.Lock()
		c.token = rotated
		if c.save != nil {
			c.save(rotated)
		}
		c.mu.Unlock()
	}
	if resp.StatusCode == 412 || resp.StatusCode == 403 && (result.HTTPCode == 412 || result.Code == 412) {
		return nil, expired
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("gateway returned HTTP %d", resp.StatusCode)
	}
	if parseErr != nil {
		return nil, errors.New("invalid gateway response")
	}
	if result.Code != 200 {
		return nil, fmt.Errorf("gateway returned code %d", result.Code)
	}
	return &result, nil
}
