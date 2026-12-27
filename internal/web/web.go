// Package web is the HTTP client the plugins share.
package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Browser is the default user agent.
const Browser = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

var ErrNotFound = errors.New("not found")

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

// Site is a polite HTTP client: requests are spaced apart, and none are sent
// for a while after the site says there were too many.
type Site struct {
	// UserAgent is sent with every request.
	UserAgent string

	base   string
	client *http.Client
	gap    time.Duration
	mu     sync.Mutex
	next   time.Time
	paused time.Time

	// DefaultPause is how long to stop when the site does not say.
	DefaultPause time.Duration
}

const (
	maxPause = 30 * time.Minute
	// Silo gives a plugin 30 seconds to answer. A turn further off than this
	// fails at once, and Silo tries the file again later.
	maxWait = 15 * time.Second
)

// Pause stops requests for as long as the site's Retry-After asks.
func (s *Site) Pause(retryAfter string) {
	d := s.DefaultPause
	if n := atoi(retryAfter); n > 0 && len(retryAfter) < 6 {
		d = min(max(time.Duration(n)*time.Second, 5*time.Second), maxPause)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paused = time.Now().Add(d)
	if s.next.Before(s.paused) {
		s.next = s.paused
	}
}

func New(base string, gap time.Duration) *Site {
	return &Site{UserAgent: Browser, DefaultPause: 2 * time.Minute, base: base, gap: gap, client: &http.Client{Timeout: 15 * time.Second}}
}

// Wait blocks until it is this request's turn. Turns are gap apart and none
// falls in a pause, including one that starts while waiting.
func (s *Site) Wait(ctx context.Context) error {
	deadline := time.Now().Add(maxWait)
	for {
		s.mu.Lock()
		at := time.Now()
		if s.next.After(at) {
			at = s.next
		}
		if at.After(deadline) {
			s.mu.Unlock()
			return fmt.Errorf("busy or asked to slow down, next request possible in %s", time.Until(at).Round(time.Second))
		}
		s.next = at.Add(s.gap)
		s.mu.Unlock()
		select {
		case <-time.After(time.Until(at)):
		case <-ctx.Done():
			return ctx.Err()
		}
		s.mu.Lock()
		paused := time.Now().Before(s.paused)
		s.mu.Unlock()
		if !paused {
			return nil
		}
	}
}

func (s *Site) Do(ctx context.Context, method, ref string, form url.Values, header map[string]string) (string, error) {
	if err := s.Wait(ctx); err != nil {
		return "", err
	}
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, s.base+ref, body)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", s.UserAgent)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", ErrNotFound
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		s.Pause(resp.Header.Get("Retry-After"))
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return string(b), err
}

// ---- AVBase: titles, plots, cast with photos, HD art ----
