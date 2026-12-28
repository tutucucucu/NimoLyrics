package lavalink

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nimolyrics/nimolyrics/internal/config"
)

func TestHandshakeFailureDoesNotExposeCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "fixture", http.StatusUnauthorized)
	}))
	defer srv.Close()
	c := New([]config.Node{{URL: srv.URL, Password: "private-fixture"}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	err := c.connect(context.Background(), 0, "fixture", func() {}, func(Event) {})
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") || strings.Contains(err.Error(), "private-fixture") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestREST(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "fixture-secret" {
			t.Error("missing authorization")
			http.Error(w, "unauthorized", 401)
			return
		}
		switch r.URL.Path {
		case "/v4/info":
			fmt.Fprint(w, `{"sourceManagers":["youtube","spotify"]}`)
		case "/v4/loadtracks":
			if r.URL.Query().Get("identifier") != "fixture:paper" {
				t.Error("bad identifier")
			}
			fmt.Fprint(w, `{"loadType":"track","data":{"encoded":"fixture","info":{"title":"Paper Sails","author":"Fixture"}}}`)
		case "/v4/sessions/session/players/guild":
			if r.Method != "PATCH" && r.Method != "DELETE" {
				t.Error(r.Method)
			}
			w.WriteHeader(204)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New([]config.Node{{URL: srv.URL, Password: "fixture-secret"}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.node = 0
	c.session = "session"
	sources, sourceErr := c.Sources(context.Background())
	if sourceErr != nil || len(sources) != 2 || sources[0] != "youtube" {
		t.Fatal(sources, sourceErr)
	}
	tracks, e := c.Load(context.Background(), "fixture:paper")
	if e != nil || len(tracks) != 1 || tracks[0].Encoded != "fixture" {
		t.Fatal(tracks, e)
	}
	if e = c.Update(context.Background(), "guild", map[string]any{"paused": true}); e != nil {
		t.Fatal(e)
	}
	if e = c.Destroy(context.Background(), "guild"); e != nil {
		t.Fatal(e)
	}
	c.session = ""
	if _, e = c.Load(context.Background(), "x"); e != ErrUnavailable {
		t.Fatal(e)
	}
}
