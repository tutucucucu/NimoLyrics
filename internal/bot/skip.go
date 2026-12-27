package bot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

// listeners returns a complete set or an error. Unknown members must never be
// silently excluded, since that would lower the majority threshold.
func (b *Bot) listeners(ctx context.Context, guild, channel string) (map[string]bool, error) {
	if channel == "" {
		return nil, errors.New("voice channel unavailable")
	}
	state := b.session.State
	g, err := state.Guild(guild)
	if err != nil {
		return nil, err
	}
	type listener struct {
		id   string
		user *discordgo.User
	}
	var members []listener
	state.RLock()
	for _, v := range g.VoiceStates {
		if v == nil || v.ChannelID != channel {
			continue
		}
		var u *discordgo.User
		if v.Member != nil {
			u = v.Member.User
		}
		members = append(members, listener{v.UserID, u})
	}
	state.RUnlock()
	eligible := make(map[string]bool, len(members))
	for _, m := range members {
		u := m.user
		if u == nil {
			if cached, e := state.Member(guild, m.id); e == nil {
				u = cached.User
			}
		}
		if u == nil {
			member, e := b.session.GuildMember(guild, m.id, discordgo.WithContext(ctx))
			if e != nil || member == nil || member.User == nil {
				return nil, errors.New("listener information unavailable")
			}
			u = member.User
		}
		if !u.Bot {
			eligible[m.id] = true
		}
	}
	return eligible, nil
}

// Called with the player locked by both slash commands and components.
func (b *Bot) voteSkip(ctx context.Context, guild string, p *player.Player, user string, privileged bool) (string, bool, error) {
	if p.Current == nil || p.PendingEnd != "" {
		return "", false, errors.New("nothing is playing")
	}
	eligible, err := b.listeners(ctx, guild, p.VoiceChannel)
	if err != nil {
		return "", false, err
	}
	r := p.VoteSkip(user, eligible, time.Now(), privileged)
	if !r.Accepted {
		return "Join the bot's voice channel to vote.", false, nil
	}
	if r.Passed {
		if err := b.advancePlayback(ctx, guild, p, player.Skip); err != nil {
			// A timeout can hide an accepted remote update. Retry through
			// the same reconciliation path used for natural completion.
			p.MarkEnded(string(player.Skip))
			p.RetryEndAt = time.Now().Add(5 * time.Second)
			b.log.Warn("skip transition failed; retrying", "guild", guild)
			return "Skip requested. The player is reconnecting and will retry.", true, nil
		}
		if p.Current == nil {
			return "Skipped. No next track was available.", true, nil
		}
		return "Skipped.", true, nil
	}
	if r.Duplicate {
		return fmt.Sprintf("You already voted. Skip vote: %d/%d.", r.Count, r.Required), false, nil
	}
	return fmt.Sprintf("Skip vote: %d/%d — %d more required.", r.Count, r.Required, r.Required-r.Count), false, nil
}

func (b *Bot) recheckVotes(guild string) {
	p := b.players.Find(guild)
	if p == nil {
		return
	}
	p.Mu.Lock()
	defer p.Mu.Unlock()
	if len(p.Votes) == 0 || p.Current == nil || p.PendingEnd != "" {
		return
	}
	ctx, cancel := context.WithTimeout(b.ctx, 15*time.Second)
	defer cancel()
	eligible, err := b.listeners(ctx, guild, p.VoiceChannel)
	if err != nil {
		return
	}
	if !p.RecountVotes(eligible, time.Now()).Passed {
		return
	}
	if err = b.advancePlayback(ctx, guild, p, player.Skip); err != nil {
		p.MarkEnded(string(player.Skip))
		p.RetryEndAt = time.Now().Add(5 * time.Second)
		b.log.Warn("vote skip failed; retrying", "guild", guild)
		b.renderPlayer(guild, p)
		return
	}
	b.persist(ctx, guild, p)
	b.renderPlayer(guild, p)
}
