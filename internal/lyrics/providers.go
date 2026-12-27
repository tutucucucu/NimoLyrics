package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Query struct {
	Title, Artist, Album, Key string
	Duration                  int64
}
type Provider string

const (
	Better Provider = "Better Lyrics"
	Unison Provider = "Unison"
	QQ     Provider = "Better Lyrics QQ"
	LRCLIB Provider = "LRCLIB"
)

type cached struct {
	doc  Document
	etag string
}
type Engine struct {
	HTTP                            *http.Client
	BetterBase, UnisonBase, LRCBase string
	Enabled                         map[Provider]bool
	BetterKey                       string
	mu                              sync.Mutex
	blocked                         map[Provider]time.Time
	unisonCache                     map[Query]cached
	slots                           chan struct{}
}

func NewEngine(enabled map[Provider]bool, key string) *Engine {
	return &Engine{HTTP: &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		BetterBase: "https://api.betterlyrics.org", UnisonBase: "https://unison.betterlyrics.org", LRCBase: "https://lrclib.net",
		Enabled: enabled, BetterKey: key, blocked: map[Provider]time.Time{}, unisonCache: map[Query]cached{}, slots: make(chan struct{}, 2)}
}

// Fetch requires a separate, affirmative rights decision for this exact track.
// No provider is contacted when authorized is false.
func (e *Engine) Fetch(ctx context.Context, q Query, authorized bool) (Document, error) {
	if !authorized || q.Title == "" || q.Artist == "" || q.Duration <= 0 {
		return Document{}, errors.New("lyrics access not authorized or metadata incomplete")
	}
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	case <-ctx.Done():
		return Document{}, ctx.Err()
	}
	var fallback *Document
	for _, p := range []Provider{Better, Unison, QQ, LRCLIB} {
		if ctx.Err() != nil {
			return Document{}, ctx.Err()
		}
		if !e.Enabled[p] {
			continue
		}
		e.mu.Lock()
		blocked := time.Now().Before(e.blocked[p])
		e.mu.Unlock()
		if blocked {
			continue
		}
		doc, err := e.fetch(ctx, p, q)
		if err == nil && len(doc.Lines) > 0 {
			if doc.Precision == Plain {
				if fallback == nil {
					saved := doc
					fallback = &saved
				}
				continue
			}
			return doc, nil
		}
	}
	if fallback != nil {
		return *fallback, nil
	}
	return Document{}, errors.New("authorized lyrics unavailable")
}
func (e *Engine) fetch(ctx context.Context, p Provider, q Query) (Document, error) {
	seconds := strconv.FormatInt((q.Duration+500)/1000, 10)
	var base, path string
	v := url.Values{}
	switch p {
	case Better, QQ:
		base = e.BetterBase
		path = "/getLyrics"
		if p == QQ {
			path = "/qq/getLyrics"
		}
		v.Set("s", q.Title)
		v.Set("a", q.Artist)
		v.Set("al", q.Album)
		v.Set("d", seconds)
	case Unison:
		base = e.UnisonBase
		path = "/lyrics"
		v.Set("song", q.Title)
		v.Set("artist", q.Artist)
		v.Set("duration", seconds)
		if q.Album != "" {
			v.Set("album", q.Album)
		}
	case LRCLIB:
		base = e.LRCBase
		path = "/api/get"
		v.Set("track_name", q.Title)
		v.Set("artist_name", q.Artist)
		v.Set("duration", seconds)
		if q.Album != "" {
			v.Set("album_name", q.Album)
		}
	}
	req, err := http.NewRequestWithContext(ctx, "GET", base+path+"?"+v.Encode(), nil)
	if err != nil {
		return Document{}, err
	}
	req.Header.Set("User-Agent", "NimoLyrics/1.0 (+https://github.com/tutucucucu/NimoLyrics)")
	if p == Better && e.BetterKey != "" {
		req.Header.Set("X-API-Key", e.BetterKey)
	}
	var old cached
	if p == Unison {
		e.mu.Lock()
		old = e.unisonCache[q]
		e.mu.Unlock()
		if old.etag != "" {
			req.Header.Set("If-None-Match", old.etag)
		}
	}
	res, err := e.HTTP.Do(req)
	if err != nil {
		return Document{}, errors.New("provider unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode == 304 && p == Unison && old.etag != "" {
		if strings.Contains(strings.ToLower(res.Header.Get("Cache-Control")), "no-store") {
			e.mu.Lock()
			delete(e.unisonCache, q)
			e.mu.Unlock()
		}
		return old.doc, nil
	}
	if res.StatusCode == 429 || res.StatusCode == 503 {
		delay, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		if delay < 1 {
			delay = 60
		}
		if delay > 3600 {
			delay = 3600
		}
		e.mu.Lock()
		e.blocked[p] = time.Now().Add(time.Duration(delay) * time.Second)
		if p == Better || p == QQ {
			e.blocked[Better] = e.blocked[p]
			e.blocked[QQ] = e.blocked[p]
		}
		e.mu.Unlock()
		return Document{}, errors.New("provider temporarily unavailable")
	}
	if res.StatusCode != 200 {
		return Document{}, errors.New("provider returned no usable result")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxText+1))
	if err != nil || len(b) > maxText {
		return Document{}, errors.New("invalid provider response")
	}
	var d Document
	switch p {
	case Better:
		var r struct {
			TTML string `json:"ttml"`
		}
		if json.Unmarshal(b, &r) != nil || r.TTML == "" {
			return d, errors.New("missing TTML")
		}
		d, err = ParseTTML(r.TTML, q.Duration)
		d.SourceURL = "https://betterlyrics.org"
	case QQ:
		var r struct {
			Lyrics   string `json:"lyrics"`
			Provider string `json:"provider"`
		}
		if json.Unmarshal(b, &r) != nil || r.Provider != "qq" {
			return d, errors.New("invalid QQ response")
		}
		d, err = ParseQRC(r.Lyrics, q.Duration)
		d.SourceURL = "https://docs.betterlyrics.org/docs/providers"
	case Unison:
		var r struct {
			Success bool `json:"success"`
			Data    struct {
				VideoID   string `json:"videoId"`
				Lyrics    string `json:"lyrics"`
				Format    string `json:"format"`
				MatchedBy string `json:"matchedBy"`
				Submitter struct {
					KeyID       string `json:"keyId"`
					DisplayName string `json:"displayName"`
				} `json:"submitter"`
				Editors []struct {
					KeyID       string `json:"keyId"`
					DisplayName string `json:"displayName"`
				} `json:"editors"`
			} `json:"data"`
		}
		if json.Unmarshal(b, &r) != nil || !r.Success || !safeID(r.Data.VideoID) || !safeID(r.Data.Submitter.KeyID) || r.Data.Submitter.DisplayName == "" || r.Data.MatchedBy == "linked_video" {
			return d, errors.New("missing reliable Unison attribution or match")
		}
		switch r.Data.Format {
		case "ttml":
			d, err = ParseTTML(r.Data.Lyrics, q.Duration)
		case "lrc":
			d, err = ParseLRC(r.Data.Lyrics, q.Duration)
		case "plain":
			d = plainDoc(r.Data.Lyrics)
		default:
			return d, errors.New("unsupported Unison format")
		}
		d.SourceURL = "https://unison.betterlyrics.org/song/" + r.Data.VideoID
		d.Credits = append(d.Credits, Credit{r.Data.Submitter.DisplayName, "https://unison.betterlyrics.org/curator/" + r.Data.Submitter.KeyID})
		for _, c := range r.Data.Editors {
			if safeID(c.KeyID) && c.DisplayName != "" && len(d.Credits) < 11 {
				d.Credits = append(d.Credits, Credit{c.DisplayName, "https://unison.betterlyrics.org/curator/" + c.KeyID})
			}
		}
	case LRCLIB:
		var r struct {
			Synced string `json:"syncedLyrics"`
			Plain  string `json:"plainLyrics"`
		}
		if json.Unmarshal(b, &r) != nil {
			return d, errors.New("invalid LRCLIB response")
		}
		if r.Synced != "" {
			d, err = ParseLRC(r.Synced, q.Duration)
		} else {
			d = plainDoc(r.Plain)
		}
		d.SourceURL = "https://lrclib.net"
	}
	if err != nil || len(d.Lines) == 0 {
		return Document{}, errors.New("lyrics unavailable")
	}
	d.Provider = string(p)
	// Unison explicitly recommends ETag revalidation. Other providers are never
	// retained in a cross-track cache. Honor no-store even for Unison.
	if p == Unison && res.Header.Get("ETag") != "" && !strings.Contains(strings.ToLower(res.Header.Get("Cache-Control")), "no-store") {
		e.mu.Lock()
		if len(e.unisonCache) >= 16 {
			for k := range e.unisonCache {
				delete(e.unisonCache, k)
				break
			}
		}
		e.unisonCache[q] = cached{d, res.Header.Get("ETag")}
		e.mu.Unlock()
	}
	return d, nil
}
func safeID(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
