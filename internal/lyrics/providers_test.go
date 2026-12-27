package lyrics

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestProviderPriorityAndRights(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/getLyrics" {
			http.Error(w, "miss", 401)
			return
		}
		if r.URL.Path == "/lyrics" {
			fmt.Fprint(w, `{"success":true,"data":{"videoId":"abc_123","format":"lrc","lyrics":"[00:01.00]Paper sails","submitter":{"keyId":"writer1","displayName":"Writer"},"editors":[{"keyId":"editor1","displayName":"Editor"}]}}`)
			return
		}
		t.Errorf("unexpected path %s", r.URL.Path)
	}))
	defer srv.Close()
	e := NewEngine(map[Provider]bool{Better: true, Unison: true, QQ: true, LRCLIB: true}, "")
	e.BetterBase = srv.URL
	e.UnisonBase = srv.URL
	e.LRCBase = srv.URL
	q := Query{Title: "Paper Sails", Artist: "Fixture Artist", Duration: 10000}
	if _, err := e.Fetch(context.Background(), q, false); err == nil || calls.Load() != 0 {
		t.Fatal("unauthorized request made")
	}
	d, err := e.Fetch(context.Background(), q, true)
	if err != nil || d.Provider != "Unison" || len(d.Credits) != 2 || calls.Load() != 2 || !strings.Contains(d.SourceURL, "abc_123") {
		t.Fatalf("%+v %v", d, err)
	}
}
func TestRateLimitAndETag(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/getLyrics" {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "limited", 429)
			return
		}
		n.Add(1)
		if r.Header.Get("If-None-Match") == "tag1" {
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", "tag1")
		fmt.Fprint(w, `{"success":true,"data":{"videoId":"abc","format":"lrc","lyrics":"[00:01.00]Light","submitter":{"keyId":"id","displayName":"Writer"}}}`)
	}))
	defer srv.Close()
	e := NewEngine(map[Provider]bool{Better: true, Unison: true}, "")
	e.BetterBase = srv.URL
	e.UnisonBase = srv.URL
	q := Query{Title: "Light", Artist: "Fixture", Duration: 5000}
	for i := 0; i < 2; i++ {
		d, err := e.Fetch(context.Background(), q, true)
		if err != nil || d.Provider != "Unison" {
			t.Fatal(d, err)
		}
	}
	if n.Load() != 2 {
		t.Fatal("missing revalidation")
	}
}
func TestUnisonWithoutCreditRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"success":true,"data":{"videoId":"abc","format":"plain","lyrics":"Original line"}}`)
	}))
	defer srv.Close()
	e := NewEngine(map[Provider]bool{Unison: true}, "")
	e.UnisonBase = srv.URL
	if _, err := e.Fetch(context.Background(), Query{Title: "T", Artist: "A", Duration: 1000}, true); err == nil {
		t.Fatal("missing attribution accepted")
	}
}
