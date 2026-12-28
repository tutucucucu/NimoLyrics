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
	if !p.Autoplay || p.Current == nil || p.Paused || p.PendingEnd != "" || p.Loop != "off" ||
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

// advancePlayback is the single transition path for natural ends and skips.
// The caller holds the guild player lock.
func (b *Bot) advancePlayback(ctx context.Context, guild string, p *player.Player, cause player.Transition) error {
	var recommendation *player.Item
	if p.Current != nil && p.Autoplay && len(p.Queue) == 0 && cause != player.Failed &&
		(cause == player.Skip || p.Loop == "off") {
		if p.AutoCandidate != nil && !p.Contains(p.AutoCandidate.Track) {
			item := *p.AutoCandidate
			recommendation = &item
		} else {
			searchCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			item, err := autoplay.Recommend(searchCtx, b.ll, p, b.cfg.SearchPrefix)
			cancel()
			if err == nil {
				recommendation = &item
			} else {
				b.log.Warn("autoplay recommendation unavailable", "guild", guild, "source_configured", b.cfg.SearchPrefix != "")
			}
		}
	}
	return p.Advance(ctx, b.ll, guild, cause, recommendation)
}

// finishPlayback retries failed remote transitions without consuming the queue.
func (b *Bot) finishPlayback(guild string, p *player.Player) {
	if p.Current == nil || p.PendingEnd == "" {
		return
	}
	previous := *p.Current
	cause := player.Transition(p.PendingEnd)
	failureHint := p.FailureHint
	ctx, cancel := context.WithTimeout(b.ctx, 20*time.Second)
	defer cancel()
	if err := b.advancePlayback(ctx, guild, p, cause); err != nil {
		p.RetryEndAt = time.Now().Add(5 * time.Second)
		b.log.Warn("advance failed; retrying", "guild", guild)
		b.renderPlayer(guild, p)
		return
	}
	if cause == player.Finished {
		if err := b.db.History(ctx, guild, previous); err != nil {
			b.log.Warn("history write failed", "guild", guild)
		}
	}
	if cause == player.Failed && p.Current == nil && p.TextChannel != "" {
		_, _ = b.session.ChannelMessageSend(p.TextChannel, playbackFailureMessage(failureHint))
	}
	b.persist(ctx, guild, p)
	b.renderPlayer(guild, p)
}

func (b *Bot) nodeEvent(e lavalink.Event, received time.Time) {
	p := b.players.Find(e.GuildID)
	if p == nil {
		return
	}
	p.Mu.Lock()
	defer p.Mu.Unlock()
	if e.Op == "event" && e.Type == "WebSocketClosedEvent" {
		b.log.Warn("lavalink voice websocket closed", "guild", e.GuildID, "code", e.Code)
		return
	}
	if p.Current == nil {
		return
	}
	if e.Op == "playerUpdate" {
		p.ApplyUpdate(e.State.Position, e.State.Time, received)
		return
	}
	if e.Op != "event" {
		return
	}
	if !p.MatchesEvent(e.Track) || p.PendingEnd != "" {
		return
	}
	if e.Type == "TrackStartEvent" {
		p.Started = true
		return
	}
	if e.Type == "TrackExceptionEvent" || e.Type == "TrackStuckEvent" {
		kind := playbackFailureKind(e.Exception.Message, e.Exception.Cause)
		b.log.Warn("playback_failure", "guild", e.GuildID, "type", e.Type, "category", kind,
			"source", diagnosticSource(e.Track.Info.SourceName),
			"severity", diagnosticSeverity(e.Exception.Severity),
			"http_status", diagnosticHTTPStatus(e.Exception.Message, e.Exception.Cause),
			"has_message", e.Exception.Message != "", "has_cause", e.Exception.Cause != "")
		// An explicit exception is not evidence that restarting the same track
		// will help. Only retry a recognized transient timeout once.
		if e.Type == "TrackExceptionEvent" && kind == "source_timeout" && b.retryEarlyTrack(e.GuildID, p) {
			return
		}
		p.FailureHint = kind
		p.MarkEnded(string(player.Failed))
		b.finishPlayback(e.GuildID, p)
		return
	}
	if e.Type != "TrackEndEvent" || (e.Reason != "finished" && e.Reason != "loadFailed") {
		return
	}
	early := p.IsEarlyEnd(time.Now())
	// loadFailed is an explicit source failure. Retrying the same encoded
	// track here can cause the next event to look like another skip.
	if e.Reason == "finished" && b.retryEarlyTrack(e.GuildID, p) {
		return
	}
	reason := e.Reason
	if early {
		reason = string(player.Failed)
	}
	if reason == string(player.Failed) {
		p.FailureHint = "load_failed"
		if early {
			p.FailureHint = "early_end"
		}
		b.log.Warn("playback_failure", "guild", e.GuildID, "type", e.Type, "reason", e.Reason, "category", p.FailureHint)
	}
	p.MarkEnded(reason)
	b.finishPlayback(e.GuildID, p)
}

// A source can terminate immediately after a stop/start or transient load
// failure. A fresh playback ID makes subsequent events for the old attempt stale.
func (b *Bot) retryEarlyTrack(guild string, p *player.Player) bool {
	ctx, cancel := context.WithTimeout(b.ctx, 8*time.Second)
	defer cancel()
	retried, err := p.RetryEarlyEnd(ctx, b.ll, guild, time.Now())
	if err != nil {
		b.log.Warn("early track retry failed", "guild", guild)
	}
	if retried {
		b.log.Info("restarted unexpectedly short playback", "guild", guild)
		b.renderPlayer(guild, p)
	}
	return retried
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
				if !p.VoteActivity.IsZero() && now.Sub(p.VoteActivity) >= player.VoteTTL {
					p.Votes = nil
					p.VoteActivity = time.Time{}
				}
				b.probePlayback(g, p, now)
				if p.PendingEnd != "" && !now.Before(p.RetryEndAt) {
					p.RetryEndAt = now.Add(30 * time.Second)
					go b.retryEnd(g, p)
				}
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
				if p.LyricsActive && p.Current != nil && p.PendingEnd == "" {
					if p.Lyrics == nil && !p.LyricLoading && !p.LyricTried {
						b.startLyrics(g, p)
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

func (b *Bot) retryEnd(g string, p *player.Player) {
	p.Mu.Lock()
	defer p.Mu.Unlock()
	if p.PendingEnd != "" {
		b.finishPlayback(g, p)
	}
}
func (b *Bot) disconnect(ctx context.Context, g string, p *player.Player) {
	_ = b.ll.Destroy(ctx, g)
	_ = b.session.ChannelVoiceJoinManual(g, "", false, true)
	p.ClearPlayback()
	p.Queue = nil
	p.Voice = lavalink.Voice{}
	p.VoiceChannel = ""
	b.persist(ctx, g, p)
	b.voiceMu.Lock()
	delete(b.voices, g)
	b.voiceMu.Unlock()
}
