package notify

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseGotifyURL_pathToken(t *testing.T) {
	cfg, err := parseGotifyURL("gotify://push.example.com/gtfya.aoU7FZv_testTokenHere/?priority=8")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Host != "push.example.com" || cfg.Token != "gtfya.aoU7FZv_testTokenHere" || cfg.Priority != 8 {
		t.Fatalf("got %+v", cfg)
	}
	if cfg.Path != "" {
		t.Fatalf("Path: got %q want empty", cfg.Path)
	}
	if cfg.messageURL() != "https://push.example.com/message" {
		t.Fatalf("messageURL: %s", cfg.messageURL())
	}
}

func TestParseGotifyURL_queryToken(t *testing.T) {
	cfg, err := parseGotifyURL("gotify://push.example.com/message?token=gtfya.longToken&priority=5&disabletls=yes")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != "gtfya.longToken" || cfg.Priority != 5 || !cfg.DisableTLS || cfg.Path != "" {
		t.Fatalf("got %+v", cfg)
	}
	if cfg.messageURL() != "http://push.example.com/message" {
		t.Fatalf("messageURL: %s", cfg.messageURL())
	}
}

func TestParseGotifyURL_subpath(t *testing.T) {
	cfg, err := parseGotifyURL("gotify://example.com/gotify/AzyoeNS.D4iJLVa/")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Path != "/gotify" || cfg.Token != "AzyoeNS.D4iJLVa" {
		t.Fatalf("got %+v", cfg)
	}
	if cfg.messageURL() != "https://example.com/gotify/message" {
		t.Fatalf("messageURL: %s", cfg.messageURL())
	}
}

func TestParseGotifyURL_unknownQuery(t *testing.T) {
	if _, err := parseGotifyURL("gotify://h/tok?foo=1"); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidate_gotifyV3Token(t *testing.T) {
	if err := Validate("gotify://push.example.com/gtfya.aoU7FZv_abcdef/"); err != nil {
		t.Fatal(err)
	}
}

func TestSendGotify(t *testing.T) {
	var (
		gotKey  string
		gotBody map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/message" {
			t.Errorf("path: %s", r.URL.Path)
		}
		gotKey = r.Header.Get("X-Gotify-Key")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":1}`))
	}))
	t.Cleanup(srv.Close)

	host := strings.TrimPrefix(srv.URL, "http://")
	err := sendGotify("gotify://"+host+"/gtfya.testToken/?priority=3&disabletls=yes", "kran: container updated", "hello")
	if err != nil {
		t.Fatal(err)
	}
	if gotKey != "gtfya.testToken" {
		t.Fatalf("X-Gotify-Key: %q", gotKey)
	}
	if gotBody["message"] != "hello" || gotBody["title"] != "kran: container updated" {
		t.Fatalf("body: %#v", gotBody)
	}
	if int(gotBody["priority"].(float64)) != 3 {
		t.Fatalf("priority: %#v", gotBody["priority"])
	}
}
