package autoplay

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"unicode"

	"github.com/nimolyrics/nimolyrics/internal/commands"
	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

type Loader interface {
	Load(context.Context, string) ([]lavalink.Track, error)
}

// Recommend searches only the operator-configured source and prefers the same artist.
func Recommend(ctx context.Context, ll Loader, p *player.Player, prefix string) (player.Item, error) {
	if p.Current != nil {
		if provider, ok := commands.Provider(p.Current.SearchProvider); ok {
			prefix = provider.Prefix
		}
	}
	if prefix == "" || p.Current == nil {
		return player.Item{}, errors.New("no authorized recommendation source")
	}
	artist := strings.TrimSpace(p.Current.Track.Info.Author)
	refreshBudget := 2
	if knownMetadata(artist) {
		for _, query := range []string{artist, artist + " songs"} {
			tracks, err := ll.Load(ctx, prefix+query)
			if err == nil {
				refreshMetadata(ctx, ll, tracks, &refreshBudget)
				if item, ok := selectTrack(tracks, p, artist, ""); ok {
					item.SearchProvider = providerForPrefix(prefix)
					return item, nil
				}
			}
		}
	}
	genre := strings.TrimSpace(p.Current.Track.Info.Genre)
	if genre != "" {
		tracks, err := ll.Load(ctx, prefix+genre)
		if err == nil {
			refreshMetadata(ctx, ll, tracks, &refreshBudget)
			if item, ok := selectTrack(tracks, p, "", genre); ok {
				item.SearchProvider = providerForPrefix(prefix)
				return item, nil
			}
		}
	}
	return player.Item{}, errors.New("no relevant new tracks")
}

func providerForPrefix(prefix string) string {
	for _, provider := range commands.SearchProviders {
		if provider.Prefix == prefix {
			return provider.ID
		}
	}
	return ""
}

// Re-resolve incomplete results only through the same configured node and
// recognized HTTPS source URLs. Keep the original encoded playable track.
func refreshMetadata(ctx context.Context, ll Loader, tracks []lavalink.Track, budget *int) {
	for i := range tracks {
		t := &tracks[i]
		if *budget <= 0 || ctx.Err() != nil {
			return
		}
		if (knownMetadata(t.Info.Title) && knownMetadata(t.Info.Author)) || !sourceURL(t.Info.SourceName, t.Info.URI) {
			continue
		}
		*budget--
		resolved, err := ll.Load(ctx, t.Info.URI)
		if err != nil {
			continue
		}
		for _, candidate := range resolved {
			if t.Info.Identifier == "" || candidate.Info.Identifier != t.Info.Identifier ||
				candidate.Info.SourceName != t.Info.SourceName {
				continue
			}
			if !knownMetadata(t.Info.Title) && knownMetadata(candidate.Info.Title) {
				t.Info.Title = candidate.Info.Title
			}
			if !knownMetadata(t.Info.Author) && knownMetadata(candidate.Info.Author) {
				t.Info.Author = candidate.Info.Author
			}
			break
		}
	}
}

func sourceURL(source, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch source {
	case "youtube":
		return host == "youtube.com" || host == "www.youtube.com" || host == "music.youtube.com" || host == "youtu.be"
	case "soundcloud":
		return host == "soundcloud.com" || host == "www.soundcloud.com"
	default:
		return false
	}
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

// Placeholder metadata cannot be used as an artist search seed.
func knownMetadata(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "unknown", "unknown title", "unknown artist", "unknown track", "n/a", "null":
		return false
	default:
		return true
	}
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
		// A source may omit the title while still providing a playable ID.
		// Keep such tracks when their artist or genre can be matched.
		if t.Encoded == "" || t.Info.IsStream || (t.Info.Identifier == "" && !knownMetadata(t.Info.Title)) ||
			p.Contains(t) || duplicateRecording(t, p) {
			continue
		}
		if artist != "" && artistKey(t.Info.Author) != "" && artistKey(t.Info.Author) == artistKey(artist) ||
			genre != "" && strings.EqualFold(strings.TrimSpace(t.Info.Genre), genre) {
			return player.Item{Track: t, Requester: "NimoLyrics autoplay"}, true
		}
	}
	return player.Item{}, false
}
