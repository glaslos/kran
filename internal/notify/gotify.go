package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const gotifyScheme = "gotify"

// gotifyConfig is a Shoutrrr-compatible Gotify service URL without the legacy
// 15-char "A…" token check (Gotify 3 issues longer gtfya.… application tokens).
type gotifyConfig struct {
	Host       string
	Path       string // server subpath, e.g. "/gotify" (no trailing slash)
	Token      string
	Priority   int
	Title      string
	DisableTLS bool
}

func isGotifyURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && strings.EqualFold(u.Scheme, gotifyScheme)
}

func parseGotifyURL(raw string) (*gotifyConfig, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("gotify url: %w", err)
	}
	if !strings.EqualFold(u.Scheme, gotifyScheme) {
		return nil, fmt.Errorf("gotify url: expected scheme %q", gotifyScheme)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("gotify url: missing host")
	}

	cfg := &gotifyConfig{
		Host:  u.Host,
		Title: "kran",
	}

	q := u.Query()
	if t := strings.TrimSpace(q.Get("token")); t != "" {
		cfg.Token = t
		cfg.Path = normalizeGotifySubpath(u.Path, true)
		q.Del("token")
	} else {
		path := strings.TrimSuffix(u.Path, "/")
		if path == "" || path == "/" {
			return nil, fmt.Errorf("gotify url: missing application token in path")
		}
		idx := strings.LastIndex(path, "/")
		cfg.Token = path[idx+1:]
		if idx > 0 {
			cfg.Path = path[:idx]
		}
		if cfg.Token == "" {
			return nil, fmt.Errorf("gotify url: missing application token in path")
		}
	}

	if v := q.Get("priority"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("gotify url: priority: %w", err)
		}
		cfg.Priority = p
	}
	if v := q.Get("title"); v != "" {
		cfg.Title = v
	}
	if v := q.Get("disabletls"); v != "" {
		cfg.DisableTLS = parseGotifyBool(v)
	}

	for key := range q {
		switch strings.ToLower(key) {
		case "priority", "title", "disabletls":
			// handled
		default:
			return nil, fmt.Errorf("gotify url: unknown query key %q", key)
		}
	}

	if cfg.Token == "" {
		return nil, fmt.Errorf("gotify url: empty token")
	}
	return cfg, nil
}

// normalizeGotifySubpath turns "/gotify/message" or "/message" into "/gotify" or "".
func normalizeGotifySubpath(path string, stripMessage bool) string {
	path = strings.TrimSuffix(path, "/")
	if path == "" || path == "/" {
		return ""
	}
	if stripMessage && (strings.HasSuffix(path, "/message") || path == "/message") {
		path = strings.TrimSuffix(path, "/message")
		if path == "" {
			return ""
		}
	}
	return path
}

func parseGotifyBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "t", "true", "yes", "y":
		return true
	default:
		return false
	}
}

func (c *gotifyConfig) messageURL() string {
	scheme := "https"
	if c.DisableTLS {
		scheme = "http"
	}
	return scheme + "://" + c.Host + c.Path + "/message"
}

type gotifyMessage struct {
	Message  string `json:"message"`
	Title    string `json:"title,omitempty"`
	Priority int    `json:"priority"`
}

func sendGotify(raw, title, body string) error {
	cfg, err := parseGotifyURL(raw)
	if err != nil {
		return err
	}
	if title != "" {
		cfg.Title = title
	}

	payload, err := json.Marshal(gotifyMessage{
		Message:  body,
		Title:    cfg.Title,
		Priority: cfg.Priority,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, cfg.messageURL(), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Gotify-Key", cfg.Token)

	client := &http.Client{Timeout: 10 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("gotify: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		msg = bytes.TrimSpace(msg)
		if len(msg) > 0 {
			return fmt.Errorf("gotify: HTTP %d: %s", res.StatusCode, msg)
		}
		return fmt.Errorf("gotify: HTTP %d", res.StatusCode)
	}
	return nil
}

func validateGotify(raw string) error {
	_, err := parseGotifyURL(raw)
	return err
}
