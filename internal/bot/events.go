package bot

import (
	"context"
	"time"

	"github.com/nimolyrics/nimolyrics/internal/autoplay"
	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

// Start a bounded background search while music is still playing. The result
// is accepted only for the same playback generation.
func (b *Bot) prefetchAutoplay(guild string, p *player.Player, now time.Time) {
	if !p.Autoplay || p.Current == nil || p.Paused || p.Loop != "off" ||
		len(p.Queue) != 0 || p.AutoCandidate != nil || p.AutoFetching || now.Before(p.AutoRetryAt) {
		return
	}
	select {
	case b.autoSlots <- struct{}{}:
	default:
		return
	}
	current := *p.Current
	snapshot := &player.Player{State: player.State{
		Current: &current,
		History: append([]player.Item(nil), p.History...),
	}}
	generation := p.AutoGeneration
	p.AutoFetching = true
	go func() {
		defer func() { <-b.autoSlots }()
		ctx, cancel := context.WithTimeout(b.ctx, 8*time.Second)
		defer cancel()
		item, err := autoplay.Recommend(ctx, b.ll, snapshot, b.cfg.SearchPrefix)
		p.Mu.Lock()
		defer p.Mu.Unlock()
		if generation != p.AutoGeneration {
			return
		}
		p.AutoFetching = false
		if !p.Autoplay || p.Current == nil || p.Loop != "off" || len(p.Queue) != 0 {
			return
		}
		if err != nil {
			p.AutoRetryAt = time.Now().Add(30 * time.Second)
			b.log.Debug("autoplay prefetch unavailable", "guild", guild)
			return
		}
		if !p.Contains(item.Track) {
			p.AutoCandidate = &item
		}
	}()
}

// Called with the player locked and an empty queue.
func (b *Bot) enqueueAutoplay(ctx context.Context, guild string, p *player.Player) bool {
	if !p.Autoplay || p.Current == nil || len(p.Queue) != 0 {
		return false
	}
	if p.AutoCandidate != nil {
		item := *p.AutoCandidate
		p.AutoCandidate = nil
		if !p.Contains(item.Track) && p.Enqueue(item) == nil {
			b.log.Info("prefetched autoplay track queued", "guild", guild)
			return true
		}
	}
	searchCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	item, err := autoplay.Recommend(searchCtx, b.ll, p, b.cfg.SearchPrefix)
	if err != nil {
		b.log.Warn("autoplay recommendation unavailable", "guild", guild, "source_configured", b.cfg.SearchPrefix != "")
		return false
	}
	if err = p.Enqueue(item); err != nil {
		b.log.Warn("autoplay queue failed", "guild", guild)
		return false
	}
	b.log.Info("autoplay track queued", "guild", guild)
	return true
}

func (b *Bot) nodeEvent(e lavalink.Event) {
	p := b.players.Get(e.GuildID)
	p.Mu.Lock()
	defer p.Mu.Unlock()
	if p.Current == nil {
		return
	}
	if e.Op == "playerUpdate" {
		if !p.Paused {
			p.Position = e.State.Position
			p.Updated = time.Now()
		}
		return
	}
	if e.Op != "event" {
		return
	}
	if e.Track.Encoded != "" && e.Track.Encoded != p.Current.Track.Encoded {
		return
	}
	if e.Type == "TrackExceptionEvent" || e.Type == "TrackStuckEvent" {
		b.log.Warn("track playback failed", "guild", e.GuildID, "type", e.Type)
		return
	}
	if e.Type != "TrackEndEvent" || (e.Reason != "finished" && e.Reason != "loadFailed") {
		return
	}
	ctx, cancel := context.WithTimeout(b.ctx, 20*time.Second)
	defer cancel()
	previous := *p.Current
	if e.Reason == "finished" && len(p.Queue) == 0 && p.Autoplay && p.Loop == "off" {
		if !b.enqueueAutoplay(ctx, e.GuildID, p) && p.TextChannel != "" {
			_, _ = b.session.ChannelMessageSend(p.TextChannel, "Autoplay couldn't find a new related track. Add a song with /play to continue.")
		}
	}
	if err := p.Next(ctx, b.ll, e.GuildID, e.Reason == "finished"); err != nil {
		b.log.Warn("advance failed", "guild", e.GuildID)
		return
	}
	if e.Reason == "finished" {
		if err := b.db.History(ctx, e.GuildID, previous); err != nil {
			b.log.Warn("history write failed", "guild", e.GuildID)
		}
	}
	b.persist(ctx, e.GuildID, p)
	b.renderPlayer(e.GuildID, p)
}
func (b *Bot) maintenance() {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-b.ctx.Done():
			return
		case now := <-tick.C:
			for g, p := range b.players.All() {
				p.Mu.Lock()
				b.prefetchAutoplay(g, p, now)
				if p.VoiceChannel != "" && p.Current == nil && !p.StayConnected && now.Sub(p.LastActivity) > b.cfg.IdleTimeout {
					ctx, cancel := context.WithTimeout(b.ctx, 4*time.Second)
					_ = b.ll.Destroy(ctx, g)
					cancel()
					_ = b.session.ChannelVoiceJoinManual(g, "", false, true)
					p.VoiceChannel = ""
					p.Voice = lavalink.Voice{}
					p.LyricsActive = false
				}
				if p.LyricsActive && p.Current != nil {
					if p.Lyrics == nil && !p.LyricLoading && !p.LyricTried {
						p.LyricLoading = true
						p.LyricTried = true
						go b.loadLyrics(g, p.Current.Track)
					}
					if p.Lyrics != nil {
						b.renderLyrics(g, p, now)
					}
				}
				if p.MessageID != "" && p.Current != nil && now.Sub(p.PlayerEdit) >= 20*time.Second {
					b.renderPlayer(g, p)
				}
				p.Mu.Unlock()
			}
		}
	}
}
func (b *Bot) disconnect(ctx context.Context, g string, p *player.Player) {
	_ = b.ll.Destroy(ctx, g)
	_ = b.session.ChannelVoiceJoinManual(g, "", false, true)
	p.InvalidateAutoplay()
	p.Current = nil
	p.Queue = nil
	p.Voice = lavalink.Voice{}
	p.VoiceChannel = ""
	p.Paused = false
	p.Lyrics = nil
	p.LyricsActive = false
	p.Touch()
	b.persist(ctx, g, p)
	b.voiceMu.Lock()
	delete(b.voices, g)
	b.voiceMu.Unlock()
}
