package autoplay

import (
	"context"
	"errors"
	"testing"

	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/player"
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

type fixtureLoader struct {
	queries []string
	tracks  []lavalink.Track
}

func (f *fixtureLoader) Load(_ context.Context, query string) ([]lavalink.Track, error) {
	f.queries = append(f.queries, query)
	if len(f.queries) == 1 {
		return nil, errors.New("temporary failure")
	}
	return f.tracks, nil
}

func TestRecommendHandlesChannelLabelsAndDuplicateUploads(t *testing.T) {
	p := player.New()
	p.Current = &player.Item{Track: lavalink.Track{Encoded: "current", Info: lavalink.Info{
		Title: "Paper Sails", Author: "Fixture Artist", Identifier: "1", SourceName: "test",
	}}}
	duplicate := lavalink.Track{Encoded: "duplicate", Info: lavalink.Info{
		Title: "Paper Sails (Official Audio)", Author: "Fixture Artist - Topic", Identifier: "2", SourceName: "test",
	}}
	next := lavalink.Track{Encoded: "next", Info: lavalink.Info{
		Title: "Glass Harbor", Author: "Fixture Artist - Topic", Identifier: "3", SourceName: "test",
	}}
	other := lavalink.Track{Encoded: "other", Info: lavalink.Info{Title: "Other", Author: "Unrelated"}}
	loader := &fixtureLoader{tracks: []lavalink.Track{duplicate, other, next}}
	item, err := Recommend(context.Background(), loader, p, "ytmsearch:")
	if err != nil || item.Track.Encoded != "next" || len(loader.queries) != 2 {
		t.Fatal(item, err, loader.queries)
	}
}

func TestRecommendRequiresConfiguredSource(t *testing.T) {
	_, err := Recommend(context.Background(), &fixtureLoader{}, player.New(), "")
	if err == nil {
		t.Fatal("expected unavailable source")
	}
}
