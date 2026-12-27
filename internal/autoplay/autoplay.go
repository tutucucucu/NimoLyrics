package autoplay

import (
	"context"
	"errors"
	"strings"

	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

// Recommend searches only the operator-configured source and prefers the same artist.
func Recommend(ctx context.Context, ll *lavalink.Client, p *player.Player, prefix string) (player.Item, error) {
	if prefix == "" || p.Current == nil {
		return player.Item{}, errors.New("no authorized recommendation source")
	}
	artist := strings.TrimSpace(p.Current.Track.Info.Author)
	var tracks []lavalink.Track
	var err error
	if artist != "" {
		tracks, err = ll.Load(ctx, prefix+artist)
		if err == nil {
			if item, ok := selectTrack(tracks, p, artist, ""); ok {
				return item, nil
			}
		}
	}
	genre := strings.TrimSpace(p.Current.Track.Info.Genre)
	if genre != "" {
		tracks, err = ll.Load(ctx, prefix+genre)
		if err == nil {
			if item, ok := selectTrack(tracks, p, "", genre); ok {
				return item, nil
			}
		}
	}
	return player.Item{}, errors.New("no relevant new tracks")
}

func selectTrack(tracks []lavalink.Track, p *player.Player, artist, genre string) (player.Item, bool) {
	for _, t := range tracks {
		if t.Encoded == "" || t.Info.IsStream || p.Contains(t) {
			continue
		}
		if artist != "" && strings.EqualFold(strings.TrimSpace(t.Info.Author), artist) ||
			genre != "" && strings.EqualFold(strings.TrimSpace(t.Info.Genre), genre) {
			return player.Item{Track: t, Requester: "NimoLyrics autoplay"}, true
		}
	}
	return player.Item{}, false
}
