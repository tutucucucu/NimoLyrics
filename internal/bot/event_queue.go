package bot

import (
	"time"

	"github.com/nimolyrics/nimolyrics/internal/lavalink"
)

type queuedEvent struct {
	event    lavalink.Event
	received time.Time
}

// Preserve websocket order per guild without blocking other guilds on REST
// requests. Position updates can be dropped under pressure. Track events cannot.
func (b *Bot) dispatchEvent(e lavalink.Event) {
	qe := queuedEvent{event: e, received: time.Now()}
	b.eventMu.Lock()
	defer b.eventMu.Unlock()
	q := b.eventQueues[e.GuildID]
	if q == nil {
		q = make(chan queuedEvent, 32)
		b.eventQueues[e.GuildID] = q
		go b.runEventQueue(e.GuildID, q)
	}
	if e.Op == "playerUpdate" {
		select {
		case q <- qe:
		default:
		}
		return
	}
	select {
	case q <- qe:
	case <-b.ctx.Done():
	}
}

func (b *Bot) runEventQueue(guild string, q chan queuedEvent) {
	idle := time.NewTimer(2 * time.Minute)
	defer idle.Stop()
	for {
		select {
		case <-b.ctx.Done():
			return
		case e := <-q:
			b.nodeEvent(e.event, e.received)
			idle.Reset(2 * time.Minute)
		case <-idle.C:
			b.eventMu.Lock()
			if len(q) == 0 {
				delete(b.eventQueues, guild)
				b.eventMu.Unlock()
				return
			}
			b.eventMu.Unlock()
			idle.Reset(2 * time.Minute)
		}
	}
}
