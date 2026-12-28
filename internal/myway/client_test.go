package myway

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestClient(url string) *Client {
	c := NewClient()
	c.Endpoint = url
	c.MinInterval = 0
	return c
}

func serve(status int, body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

func TestClientErrors(t *testing.T) {
	long := strings.Repeat("x", 400)
	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"http status":  {http.StatusBadGateway, "upstream down", "HTTP 502: upstream down"},
		"invalid json": {http.StatusOK, "<html>", "invalid JSON"},
		"null data":    {http.StatusOK, `{"data":null}`, "empty GraphQL data"},
		"no data":      {http.StatusOK, `{}`, "empty GraphQL data"},
		"long error":   {http.StatusInternalServerError, long, "…"},
	}
	for name, tc := range cases {
		srv := serve(tc.status, tc.body)
		var out any
		err := newTestClient(srv.URL).Query(context.Background(), "{ x }", nil, &out)
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
		if name == "long error" && len(err.Error()) > 400 {
			t.Errorf("long error not truncated: %d chars", len(err.Error()))
		}
	}
}

func TestClientRequestErrors(t *testing.T) {
	var out any
	c := newTestClient("http://[::1]:namedport")
	if err := c.Query(context.Background(), "{ x }", nil, &out); err == nil {
		t.Error("invalid endpoint should fail")
	}
	if err := newTestClient("http://127.0.0.1:1").Query(context.Background(), "{ x }", nil, &out); err == nil || !strings.Contains(err.Error(), "request failed") {
		t.Errorf("connection refused: %v", err)
	}
	if err := c.Query(context.Background(), "{ x }", map[string]any{"bad": make(chan int)}, &out); err == nil {
		t.Error("unmarshalable variables should fail")
	}
}

func TestClientTruncatedBody(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		buf := make([]byte, 4096)
		_, _ = conn.Read(buf)
		_, _ = conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\n{\"data\""))
		conn.Close()
	}()
	var out any
	err = newTestClient("http://"+ln.Addr().String()).Query(context.Background(), "{ x }", nil, &out)
	if err == nil || !strings.Contains(err.Error(), "reading response") {
		t.Errorf("err = %v", err)
	}
}

func TestClientResponseTooLarge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chunk := []byte(strings.Repeat(" ", 1<<20))
		for i := 0; i <= maxResponseBytes>>20; i++ {
			_, _ = w.Write(chunk)
		}
	}))
	defer srv.Close()
	var out any
	if err := newTestClient(srv.URL).Query(context.Background(), "{ x }", nil, &out); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("err = %v", err)
	}
}

func TestClientCacheExpiry(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		_, _ = w.Write([]byte(`{"data":{"n":1}}`))
	}))
	defer srv.Close()
	c := newTestClient(srv.URL)
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	var out any
	q := func(query string) {
		if err := c.Query(context.Background(), query, nil, &out); err != nil {
			t.Fatal(err)
		}
	}
	q("{ a }")
	q("{ a }")
	if hits != 1 {
		t.Fatalf("cached query hit the API %d times", hits)
	}
	now = now.Add(11 * time.Minute)
	q("{ b }") // stores b and evicts the expired a
	if _, ok := c.cache[cacheKeyFor(t, c, "{ a }")]; ok {
		t.Error("expired entry was not evicted")
	}
	q("{ a }")
	if hits != 3 {
		t.Errorf("expired entry should be refetched, hits = %d", hits)
	}
}

func cacheKeyFor(t *testing.T, c *Client, query string) string {
	t.Helper()
	_, k, err := c.encode(query, nil)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestThrottleHonoursContext(t *testing.T) {
	c := newTestClient("http://127.0.0.1:1")
	c.MinInterval = time.Hour
	c.last = time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out any
	if err := c.Query(ctx, "{ x }", nil, &out); err != context.Canceled {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestClientCacheDisabled(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		_, _ = w.Write([]byte(`{"data":{"n":1}}`))
	}))
	defer srv.Close()
	c := newTestClient(srv.URL)
	c.CacheTTL = 0
	var out any
	for i := 0; i < 2; i++ {
		if err := c.Query(context.Background(), "{ a }", nil, &out); err != nil {
			t.Fatal(err)
		}
	}
	if hits != 2 || len(c.cache) != 0 {
		t.Errorf("with CacheTTL 0: hits %d, cached %d", hits, len(c.cache))
	}
}
