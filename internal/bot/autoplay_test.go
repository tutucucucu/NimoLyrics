package bot

import (
	"testing"
	"time"

	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

func TestPrefetchSkipsPausedAndInvalidates(t *testing.T) {
	p := player.New()
	p.Autoplay = true
	p.Paused = true
	p.Current = &player.Item{Track: lavalink.Track{Encoded: "current"}}
	b := &Bot{autoSlots: make(chan struct{}, 1)}
	b.prefetchAutoplay("guild", p, time.Now())
	if p.AutoFetching || len(b.autoSlots) != 0 {
		t.Fatal("paused player should not prefetch")
	}
	p.AutoCandidate = &player.Item{}
	p.AutoFetching = true
	generation := p.AutoGeneration
	p.InvalidateAutoplay()
	if p.AutoGeneration == generation || p.AutoCandidate != nil || p.AutoFetching {
		t.Fatal("old prefetch was not invalidated")
	}
}
