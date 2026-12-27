package bot

import (
	"context"
	"time"

	"github.com/nimolyrics/nimolyrics/internal/player"
)

// Lavalink normally sends TrackEndEvent. If it was missed, check the remote
// player before advancing; never infer completion from the local clock alone.
func (b *Bot) probePlayback(guild string, p *player.Player, now time.Time) {
	if !p.NeedsProbe(now) {
		return
	}
	id, barrier := p.PlaybackID, p.ClockBarrier
	p.ProbeInFlight = true
	p.NextProbeAt = now.Add(15 * time.Second)
	go func() {
		ctx, cancel := context.WithTimeout(b.ctx, 8*time.Second)
		defer cancel()
		remote, err := b.ll.Player(ctx, guild)
		p.Mu.Lock()
		defer p.Mu.Unlock()
		if p.PlaybackID != id || !p.ClockBarrier.Equal(barrier) {
			return
		}
		p.ProbeInFlight = false
		if err != nil || p.Current == nil || p.PendingEnd != "" {
			return
		}
		if remote.Track == nil {
			p.MarkEnded(string(player.Finished))
			b.finishPlayback(guild, p)
			return
		}
		if !p.MatchesEvent(*remote.Track) {
			return
		}
		p.Started = true
		p.Paused = remote.Paused
		p.Position = remote.State.Position
		p.Updated = time.Now()
		if remote.Paused || remote.State.Position < p.Current.Track.Info.Length {
			p.AtEndSince = time.Time{}
		} else if !p.AtEndSince.IsZero() && time.Since(p.AtEndSince) >= 30*time.Second {
			p.MarkEnded(string(player.Finished))
			b.finishPlayback(guild, p)
		}
	}()
}
