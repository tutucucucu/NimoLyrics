package player

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/lyrics"
)

type Item struct {
	Track     lavalink.Track `json:"track"`
	Requester string         `json:"requester"`
}

func Key(t lavalink.Track) string {
	if t.Info.SourceName != "" && t.Info.Identifier != "" {
		return t.Info.SourceName + ":" + t.Info.Identifier
	}
	return t.Encoded
}

type State struct {
	LyricPage                            int
	Current                              *Item
	Queue, History                       []Item
	Paused, Autoplay, StayConnected      bool
	Volume                               int
	Loop, Filter                         string
	Position                             int64
	Updated                              time.Time
	Voice                                lavalink.Voice
	VoiceChannel, TextChannel, MessageID string
	LastActivity                         time.Time
	Lyrics                               *lyrics.Document
	LyricsActive                         bool
	LyricsMessage, LyricsChannel         string
	LyricIndex                           int
	LyricEdit                            time.Time
	LyricLoading                         bool
	LyricTried                           bool
	PlayerEdit                           time.Time
	Initialized                          bool
	SettingsRoles                        []string
}

// Player state is protected by Mu. Callers hold it while issuing a sequence of
// Lavalink operations and committing the corresponding state changes.
type Player struct {
	Mu sync.Mutex
	State
	// Autoplay candidates are kept outside the user queue until needed.
	AutoCandidate  *Item
	AutoFetching   bool
	AutoGeneration uint64
	AutoRetryAt    time.Time
}

// InvalidateAutoplay discards results from the previous playback generation.
// The caller must hold Mu.
func (p *Player) InvalidateAutoplay() {
	p.AutoGeneration++
	p.AutoCandidate = nil
	p.AutoFetching = false
	p.AutoRetryAt = time.Time{}
}

func New() *Player {
	return &Player{State: State{Volume: 100, Loop: "off", Filter: "off", LastActivity: time.Now()}}
}
func (p *Player) PositionNow(now time.Time) int64 {
	n := p.Position
	if p.Current != nil && !p.Paused && !p.Updated.IsZero() {
		elapsed := now.Sub(p.Updated).Milliseconds()
		if p.Filter == "nightcore" {
			elapsed = elapsed * 115 / 100
		}
		n += elapsed
	}
	if n < 0 {
		n = 0
	}
	if p.Current != nil && !p.Current.Track.Info.IsStream && p.Current.Track.Info.Length > 0 && n > p.Current.Track.Info.Length {
		n = p.Current.Track.Info.Length
	}
	return n
}
func (p *Player) Touch() { p.LastActivity = time.Now() }
func (p *Player) Remember(item Item) {
	p.History = append(p.History, item)
	if len(p.History) > 50 {
		p.History = append([]Item(nil), p.History[len(p.History)-50:]...)
	}
}
func (p *Player) Enqueue(items ...Item) error {
	if len(p.Queue)+len(items) > 200 {
		return errors.New("queue limit is 200 tracks")
	}
	p.Queue = append(p.Queue, items...)
	p.Touch()
	return nil
}
func (p *Player) Shuffle() {
	rand.Shuffle(len(p.Queue), func(i, j int) { p.Queue[i], p.Queue[j] = p.Queue[j], p.Queue[i] })
	p.Touch()
}
func (p *Player) Contains(t lavalink.Track) bool {
	k := Key(t)
	if p.Current != nil && Key(p.Current.Track) == k {
		return true
	}
	for _, list := range [][]Item{p.Queue, p.History} {
		for _, x := range list {
			if Key(x.Track) == k {
				return true
			}
		}
	}
	return false
}
func Filters(mode string) map[string]any {
	f := map[string]any{}
	switch mode {
	case "bass":
		f["equalizer"] = []map[string]any{{"band": 0, "gain": 0.2}, {"band": 1, "gain": 0.15}}
	case "nightcore":
		f["timescale"] = map[string]float64{"speed": 1.15, "pitch": 1.15, "rate": 1}
	}
	return f
}

// Start commits only after the remote player accepts the track.
func (p *Player) Start(ctx context.Context, ll *lavalink.Client, guild string, item Item, position int64) error {
	body := map[string]any{"track": map[string]any{"encoded": item.Track.Encoded}, "position": position, "paused": false, "volume": p.Volume, "filters": Filters(p.Filter)}
	if err := ll.Update(ctx, guild, body); err != nil {
		return err
	}
	p.InvalidateAutoplay()
	p.Current = &item
	p.Position = position
	p.Updated = time.Now()
	p.Paused = false
	p.Lyrics = nil
	p.LyricPage = 0
	p.LyricIndex = -2
	p.LyricLoading = false
	p.LyricTried = false
	p.Touch()
	return nil
}
func (p *Player) Pause(ctx context.Context, ll *lavalink.Client, guild string, paused bool) error {
	if p.Current == nil {
		return errors.New("nothing is playing")
	}
	if err := ll.Update(ctx, guild, map[string]any{"paused": paused}); err != nil {
		return err
	}
	p.Position = p.PositionNow(time.Now())
	p.Updated = time.Now()
	p.Paused = paused
	p.Touch()
	return nil
}
func (p *Player) Seek(ctx context.Context, ll *lavalink.Client, guild string, pos int64) error {
	if p.Current == nil || !p.Current.Track.Info.IsSeekable || pos < 0 || pos > p.Current.Track.Info.Length {
		return errors.New("invalid seek position")
	}
	if err := ll.Update(ctx, guild, map[string]any{"position": pos}); err != nil {
		return err
	}
	p.Position = pos
	p.Updated = time.Now()
	p.Touch()
	return nil
}
func (p *Player) Next(ctx context.Context, ll *lavalink.Client, guild string, natural bool) error {
	if natural && p.Loop == "track" && p.Current != nil {
		return p.Start(ctx, ll, guild, *p.Current, 0)
	}
	if natural && p.Loop == "queue" && p.Current != nil {
		if len(p.Queue) < 200 {
			p.Queue = append(p.Queue, *p.Current)
		}
	}
	if len(p.Queue) == 0 {
		if p.Current != nil {
			p.Remember(*p.Current)
		}
		p.Current = nil
		p.Position = 0
		p.Paused = false
		p.Touch()
		return nil
	}
	next := p.Queue[0]
	previous := p.Current
	if err := p.Start(ctx, ll, guild, next, 0); err != nil {
		return err
	}
	if previous != nil {
		p.Remember(*previous)
	}
	p.Queue = p.Queue[1:]
	return nil
}
func (p *Player) Previous(ctx context.Context, ll *lavalink.Client, guild string) error {
	if len(p.History) == 0 {
		return errors.New("no previous track")
	}
	prev := p.History[len(p.History)-1]
	current := p.Current
	if err := p.Start(ctx, ll, guild, prev, 0); err != nil {
		return err
	}
	p.History = p.History[:len(p.History)-1]
	if current != nil && len(p.Queue) < 200 {
		p.Queue = append([]Item{*current}, p.Queue...)
	}
	return nil
}
func (p *Player) Stop(ctx context.Context, ll *lavalink.Client, guild string) error {
	if err := ll.Update(ctx, guild, map[string]any{"track": map[string]any{"encoded": nil}}); err != nil {
		return err
	}
	p.InvalidateAutoplay()
	p.Current = nil
	p.Queue = nil
	p.Position = 0
	p.Paused = false
	p.Lyrics = nil
	p.LyricsActive = false
	p.Touch()
	return nil
}

type Manager struct {
	mu      sync.Mutex
	players map[string]*Player
}

func NewManager() *Manager { return &Manager{players: map[string]*Player{}} }
func (m *Manager) Get(id string) *Player {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.players[id]
	if p == nil {
		p = New()
		m.players[id] = p
	}
	return p
}
func (m *Manager) All() map[string]*Player {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]*Player, len(m.players))
	for k, v := range m.players {
		out[k] = v
	}
	return out
}
func (m *Manager) Delete(id string) { m.mu.Lock(); delete(m.players, id); m.mu.Unlock() }
