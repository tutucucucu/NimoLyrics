package autoplay

import (
	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/player"
	"testing"
)

func TestSelectRelevantUniqueTrack(t *testing.T) {
	p := player.New()
	a := lavalink.Track{Encoded: "a", Info: lavalink.Info{Identifier: "a", SourceName: "test", Author: "Artist", Genre: "Jazz"}}
	b := lavalink.Track{Encoded: "b", Info: lavalink.Info{Identifier: "b", SourceName: "test", Author: "Other", Genre: "Jazz"}}
	p.Remember(player.Item{Track: a})
	if _, ok := selectTrack([]lavalink.Track{a, b}, p, "Artist", ""); ok {
		t.Fatal("duplicate or unrelated result")
	}
	if item, ok := selectTrack([]lavalink.Track{a, b}, p, "", "jazz"); !ok || item.Track.Encoded != "b" {
		t.Fatal(item, ok)
	}
}
