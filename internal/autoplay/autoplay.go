package autoplay

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

type Loader interface {
	Load(context.Context, string) ([]lavalink.Track, error)
}

// Recommend searches only the operator-configured source and prefers the same artist.
func Recommend(ctx context.Context, ll Loader, p *player.Player, prefix string) (player.Item, error) {
	if prefix == "" || p.Current == nil {
		return player.Item{}, errors.New("no authorized recommendation source")
	}
	artist := strings.TrimSpace(p.Current.Track.Info.Author)
	if artist != "" {
		for _, query := range []string{artist, artist + " songs"} {
			tracks, err := ll.Load(ctx, prefix+query)
			if err == nil {
				if item, ok := selectTrack(tracks, p, artist, ""); ok {
					return item, nil
				}
			}
		}
	}
	genre := strings.TrimSpace(p.Current.Track.Info.Genre)
	if genre != "" {
		tracks, err := ll.Load(ctx, prefix+genre)
		if err == nil {
			if item, ok := selectTrack(tracks, p, "", genre); ok {
				return item, nil
			}
		}
	}
	return player.Item{}, errors.New("no relevant new tracks")
}

// Music sources often append channel labels to artist names.
func artistKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, suffix := range []string{" - topic", " official artist channel", " official", "vevo"} {
		if strings.HasSuffix(s, suffix) {
			s = strings.TrimSpace(strings.TrimSuffix(s, suffix))
			break
		}
	}
	return strings.Join(strings.Fields(s), " ")
}

func titleKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, suffix := range []string{" (official audio)", " (official video)", " [official audio]", " [official video]"} {
		s = strings.TrimSuffix(s, suffix)
	}
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")
}

func duplicateRecording(t lavalink.Track, p *player.Player) bool {
	title := titleKey(t.Info.Title)
	artist := artistKey(t.Info.Author)
	if title == "" || artist == "" {
		return false
	}
	same := func(item player.Item) bool {
		return titleKey(item.Track.Info.Title) == title && artistKey(item.Track.Info.Author) == artist
	}
	if p.Current != nil && same(*p.Current) {
		return true
	}
	for _, items := range [][]player.Item{p.Queue, p.History} {
		for _, item := range items {
			if same(item) {
				return true
			}
		}
	}
	return false
}

func selectTrack(tracks []lavalink.Track, p *player.Player, artist, genre string) (player.Item, bool) {
	for _, t := range tracks {
		if t.Encoded == "" || t.Info.IsStream || p.Contains(t) || duplicateRecording(t, p) {
			continue
		}
		if artist != "" && artistKey(t.Info.Author) != "" && artistKey(t.Info.Author) == artistKey(artist) ||
			genre != "" && strings.EqualFold(strings.TrimSpace(t.Info.Genre), genre) {
			return player.Item{Track: t, Requester: "NimoLyrics autoplay"}, true
		}
	}
	return player.Item{}, false
}
