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
	a := lavalink.Track{Encoded: "a", Info: lavalink.Info{Identifier: "a", SourceName: "test", Title: "Paper Sails", Author: "Artist", Genre: "Jazz"}}
	b := lavalink.Track{Encoded: "b", Info: lavalink.Info{Identifier: "b", SourceName: "test", Title: "Glass Harbor", Author: "Other", Genre: "Jazz"}}
	p.Remember(player.Item{Track: a})
	if _, ok := selectTrack([]lavalink.Track{a, b}, p, "Artist", ""); ok {
		t.Fatal("duplicate or unrelated result")
	}
	if item, ok := selectTrack([]lavalink.Track{a, b}, p, "", "jazz"); !ok || item.Track.Encoded != "b" {
		t.Fatal(item, ok)
	}
}

func TestAutoplayRejectsUnknownMetadata(t *testing.T) {
	p := player.New()
	tracks := []lavalink.Track{
		{Encoded: "a", Info: lavalink.Info{Title: "Unknown", Author: "Artist"}},
		{Encoded: "b", Info: lavalink.Info{Title: "Paper Sails", Author: ""}},
		{Encoded: "c", Info: lavalink.Info{Title: "Glass Harbor", Author: "Artist"}},
	}
	item, ok := selectTrack(tracks, p, "Artist", "")
	if !ok || item.Track.Encoded != "c" {
		t.Fatal("expected track with complete metadata", item, ok)
	}
}

func TestAutoplayAllowsIdentifiableTrackWithoutTitle(t *testing.T) {
	tracks := []lavalink.Track{{Encoded: "playable", Info: lavalink.Info{
		Identifier: "id", SourceName: "youtube", Title: "Unknown", Author: "Artist",
	}}}
	item, ok := selectTrack(tracks, player.New(), "Artist", "")
	if !ok || item.Track.Encoded != "playable" {
		t.Fatal("expected identifiable playable track to remain eligible")
	}
}

type metadataLoader struct {
	tracks  []lavalink.Track
	calls   int
	queries []string
}

func (m *metadataLoader) Load(_ context.Context, query string) ([]lavalink.Track, error) {
	m.calls++
	m.queries = append(m.queries, query)
	return m.tracks, nil
}

func TestRecommendUsesSelectedSoundCloud(t *testing.T) {
	p := player.New()
	p.Current = &player.Item{SearchProvider: "sc", Track: lavalink.Track{Info: lavalink.Info{Title: "Paper Sails", Author: "Artist"}}}
	loader := &metadataLoader{tracks: []lavalink.Track{{Encoded: "next", Info: lavalink.Info{Title: "Glass Harbor", Author: "Artist"}}}}
	item, err := Recommend(context.Background(), loader, p, "ytmsearch:")
	if err != nil || len(loader.queries) != 1 || loader.queries[0] != "scsearch:Artist" || item.SearchProvider != "sc" {
		t.Fatal(item, err, loader.queries)
	}
}

func TestRefreshMetadataKeepsOriginalTrackIdentity(t *testing.T) {
	tracks := []lavalink.Track{{Encoded: "original", Info: lavalink.Info{
		Identifier: "abc", SourceName: "youtube", URI: "https://www.youtube.com/watch?v=abc",
		Title: "Unknown", Author: "Artist",
	}}}
	loader := &metadataLoader{tracks: []lavalink.Track{
		{Info: lavalink.Info{Identifier: "wrong", SourceName: "youtube", Title: "Wrong"}},
		{Info: lavalink.Info{Identifier: "abc", SourceName: "youtube", Title: "Paper Sails"}},
	}}
	budget := 2
	refreshMetadata(context.Background(), loader, tracks, &budget)
	if tracks[0].Info.Title != "Paper Sails" || tracks[0].Encoded != "original" || loader.calls != 1 {
		t.Fatal("metadata refresh did not preserve track identity")
	}
	if sourceURL("youtube", "https://www.youtube.com.evil.test/watch?v=abc") ||
		sourceURL("youtube", "http://www.youtube.com/watch?v=abc") {
		t.Fatal("unsafe source URL accepted")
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
