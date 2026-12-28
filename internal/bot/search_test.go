package bot

import (
	"testing"
	"time"

	"github.com/nimolyrics/nimolyrics/internal/commands"
)

func TestSearchRetryOwnershipAndExpiry(t *testing.T) {
	b := &Bot{searches: map[string]searchRequest{
		"one":     {query: "original fixture", user: "user", guild: "guild", expires: time.Now().Add(time.Minute)},
		"expired": {user: "user", guild: "guild", expires: time.Now().Add(-time.Second)},
	}}
	if _, ok := b.takeSearch("one", "other", "guild"); ok {
		t.Fatal("another user claimed search")
	}
	if _, ok := b.takeSearch("one", "user", "other"); ok {
		t.Fatal("another guild claimed search")
	}
	if _, ok := b.takeSearch("expired", "user", "guild"); ok {
		t.Fatal("expired search accepted")
	}
	if r, ok := b.takeSearch("one", "user", "guild"); !ok || r.query != "original fixture" {
		t.Fatal("original query lost")
	}
	if _, ok := b.takeSearch("one", "user", "guild"); ok {
		t.Fatal("search replay accepted")
	}
}

func TestPlaySearchSchema(t *testing.T) {
	for _, cmd := range commands.Definitions() {
		if cmd.Name != "play" {
			continue
		}
		found := false
		for _, option := range cmd.Options {
			if option.Name == "authorized" {
				t.Fatal("obsolete confirmation option")
			}
			if option.Name == "query" && option.Required {
				t.Fatal("attachment-only play must remain valid")
			}
			if option.Name == "filter" {
				found = true
				if option.Required || len(option.Choices) != 6 {
					t.Fatal("filter must be optional with six sources")
				}
			}
		}
		if !found {
			t.Fatal("missing provider filter")
		}
		return
	}
	t.Fatal("missing play command")
}
