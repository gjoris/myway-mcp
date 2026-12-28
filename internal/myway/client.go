// Package myway talks to the public GraphQL API behind www.myway.be.
//
// Everything the API returns is treated as untrusted data: it is decoded as
// JSON into fixed structs and never interpreted or executed.
package myway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultEndpoint is the GraphQL endpoint used by the MyWay frontend.
	DefaultEndpoint = "https://www.myway.be/graphql"
	// BaseURL is prepended to the relative listing URLs the API returns.
	BaseURL = "https://www.myway.be"
	// DefaultUserAgent is a plain browser User-Agent without personal data.
	DefaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

	maxResponseBytes = 32 << 20
)

// Client is a throttled, caching GraphQL client.
type Client struct {
	Endpoint    string
	UserAgent   string
	Language    string // Accept-Language sent to the API ("nl" or "fr")
	MinInterval time.Duration
	CacheTTL    time.Duration
	HTTP        *http.Client

	mu      sync.Mutex // serialises requests (throttle)
	last    time.Time
	cacheMu sync.Mutex
	cache   map[string]cacheEntry
	now     func() time.Time
}

type cacheEntry struct {
	data    json.RawMessage
	expires time.Time
}

// NewClient returns a client with polite defaults: ≥1 s between requests and a
// 10 minute response cache.
func NewClient() *Client {
	return &Client{
		Endpoint:    DefaultEndpoint,
		UserAgent:   DefaultUserAgent,
		Language:    "nl",
		MinInterval: 1100 * time.Millisecond,
		CacheTTL:    10 * time.Minute,
		HTTP:        &http.Client{Timeout: 30 * time.Second},
		cache:       map[string]cacheEntry{},
		now:         time.Now,
	}
}

type gqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// Query runs a GraphQL query and decodes the "data" object into out.
func (c *Client) Query(ctx context.Context, query string, vars map[string]any, out any) error {
	body, key, err := c.encode(query, vars)
	if err != nil {
		return err
	}
	if data, ok := c.cached(key); ok {
		return json.Unmarshal(data, out)
	}
	data, err := c.do(ctx, body)
	if err != nil {
		return err
	}
	c.store(key, data)
	return json.Unmarshal(data, out)
}

// encode builds the request body and its cache key (language + body).
func (c *Client) encode(query string, vars map[string]any) (body []byte, key string, err error) {
	body, err = json.Marshal(gqlRequest{Query: query, Variables: vars})
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(append([]byte(c.Language+"\x00"), body...))
	return body, hex.EncodeToString(sum[:]), nil
}

func (c *Client) cached(key string) (json.RawMessage, bool) {
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()
	e, ok := c.cache[key]
	if !ok || c.now().After(e.expires) {
		delete(c.cache, key)
		return nil, false
	}
	return e.data, true
}

func (c *Client) store(key string, data json.RawMessage) {
	if c.CacheTTL <= 0 {
		return
	}
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()
	now := c.now()
	for k, e := range c.cache { // drop expired entries so the cache stays small
		if now.After(e.expires) {
			delete(c.cache, k)
		}
	}
	c.cache[key] = cacheEntry{data: data, expires: now.Add(c.CacheTTL)}
}

func (c *Client) throttle(ctx context.Context) error {
	if wait := c.MinInterval - c.now().Sub(c.last); wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
	c.last = c.now()
	return nil
}

func (c *Client) do(ctx context.Context, body []byte) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.throttle(ctx); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", c.Language)
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("myway: request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("myway: reading response: %w", err)
	}
	if len(raw) > maxResponseBytes {
		return nil, errors.New("myway: response too large")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("myway: HTTP %d: %s", resp.StatusCode, snippet(raw))
	}
	var gr gqlResponse
	if err := json.Unmarshal(raw, &gr); err != nil {
		return nil, fmt.Errorf("myway: invalid JSON response: %w", err)
	}
	if len(gr.Errors) > 0 {
		msgs := make([]string, 0, len(gr.Errors))
		for _, e := range gr.Errors {
			msgs = append(msgs, e.Message)
		}
		return nil, fmt.Errorf("myway: GraphQL error (the site's schema may have changed): %s", snippet([]byte(strings.Join(msgs, "; "))))
	}
	if len(gr.Data) == 0 || string(gr.Data) == "null" {
		return nil, errors.New("myway: empty GraphQL data")
	}
	return gr.Data, nil
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}
