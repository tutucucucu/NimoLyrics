package player

import (
	"context"
	"errors"
	"math/rand/v2"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/lyrics"
)

type Item struct {
	Track          lavalink.Track `json:"track"`
	Requester      string         `json:"requester"`
	RequesterID    string         `json:"requesterId,omitempty"`
	SearchProvider string         `json:"searchProvider,omitempty"`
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
	PlaybackID                           string
	Started                              bool
	PendingEnd                           string
	ClockBarrier                         time.Time
	LastRemoteTime                       int64
}

// Player state is protected by Mu. Callers hold it while issuing a sequence of
// Lavalink operations and committing the corresponding state changes.
type Player struct {
	Mu sync.Mutex
	State
	// Autoplay candidates are kept outside the user queue until needed.
	AutoCandidate   *Item
	AutoFetching    bool
	AutoGeneration  uint64
	AutoRetryAt     time.Time
	LyricGeneration uint64
	LyricCancel     context.CancelFunc
	Votes           map[string]bool
	VoteActivity    time.Time
	RetryEndAt      time.Time
	AtEndSince      time.Time
	NextProbeAt     time.Time
	ProbeInFlight   bool
	EarlyRetries    int
	PlaybackBegan   time.Time
	FailureHint     string
	startAttempt    *startAttempt
}

type Transport interface {
	Update(context.Context, string, any) error
}

type remoteReader interface {
	Player(context.Context, string) (lavalink.RemotePlayer, error)
}

type startAttempt struct {
	id, encoded string
	position    int64
}

var playbackSequence atomic.Uint64

func (p *Player) InvalidateLyrics() {
	p.LyricGeneration++
	if p.LyricCancel != nil {
		p.LyricCancel()
		p.LyricCancel = nil
	}
	p.Lyrics = nil
	p.LyricLoading = false
	p.LyricTried = false
	p.LyricPage = 0
	p.LyricIndex = -2
}

func (p *Player) resetPlayback() {
	p.InvalidateAutoplay()
	p.InvalidateLyrics()
	p.Votes = nil
	p.VoteActivity = time.Time{}
	p.PendingEnd = ""
	p.RetryEndAt = time.Time{}
	p.PlaybackID = ""
	p.Started = false
	p.ClockBarrier = time.Time{}
	p.LastRemoteTime = 0
	p.AtEndSince = time.Time{}
	p.NextProbeAt = time.Time{}
	p.ProbeInFlight = false
	p.EarlyRetries = 0
	p.PlaybackBegan = time.Time{}
	p.FailureHint = ""
	p.startAttempt = nil
}

// ClearPlayback invalidates all work associated with the current track.
// The caller must hold Mu.
func (p *Player) ClearPlayback() {
	p.resetPlayback()
	p.Current = nil
	p.Position = 0
	p.Paused = false
	p.LyricsActive = false
	p.Touch()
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
	if p.Current != nil && !p.Paused && p.PendingEnd == "" && !p.Updated.IsZero() {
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
	return p.Insert(len(p.Queue)+1, items...)
}

// Insert uses one-based positions in the waiting queue. The caller holds Mu.
func (p *Player) Insert(position int, items ...Item) error {
	if position < 1 || position > len(p.Queue)+1 {
		return errors.New("invalid queue position")
	}
	if len(p.Queue)+len(items) > 200 {
		return errors.New("queue limit is 200 tracks")
	}
	// Copy the input first so callers can insert a slice of the current queue.
	added := append([]Item(nil), items...)
	index := position - 1
	oldLen := len(p.Queue)
	p.Queue = append(p.Queue, added...)
	copy(p.Queue[index+len(added):], p.Queue[index:oldLen])
	copy(p.Queue[index:], added)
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

// Start commits only after the remote player accepts the track. A fresh ID
// distinguishes a loop from a delayed event for the same encoded track.
func (p *Player) Start(ctx context.Context, ll Transport, guild string, item Item, position int64) error {
	attempt := p.startAttempt
	if attempt == nil || attempt.encoded != item.Track.Encoded || attempt.position != position {
		attempt = &startAttempt{id: strconv.FormatUint(playbackSequence.Add(1), 10), encoded: item.Track.Encoded, position: position}
		p.startAttempt = attempt
	} else if reader, ok := ll.(remoteReader); ok {
		// A lost HTTP response may hide an accepted update. Reconcile before retrying.
		remote, err := reader.Player(ctx, guild)
		if err != nil {
			return err
		}
		if remote.Track != nil && remote.Track.UserData != nil && remote.Track.UserData.PlaybackID == attempt.id {
			p.commitStart(item, position, attempt.id)
			p.Position, p.Paused, p.Started = remote.State.Position, remote.Paused, true
			return nil
		}
	}
	id := attempt.id
	body := map[string]any{"track": map[string]any{"encoded": item.Track.Encoded, "userData": lavalink.TrackUserData{PlaybackID: id}}, "position": position, "paused": false, "volume": p.Volume, "filters": Filters(p.Filter)}
	if err := ll.Update(ctx, guild, body); err != nil {
		if reader, ok := ll.(remoteReader); ok && ctx.Err() == nil {
			checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			remote, checkErr := reader.Player(checkCtx, guild)
			cancel()
			if checkErr == nil && remote.Track != nil && remote.Track.UserData != nil && remote.Track.UserData.PlaybackID == id {
				p.commitStart(item, position, id)
				p.Position, p.Paused, p.Started = remote.State.Position, remote.Paused, true
				return nil
			}
		}
		return err
	}
	p.commitStart(item, position, id)
	return nil
}

func (p *Player) commitStart(item Item, position int64, id string) {
	p.resetPlayback()
	p.Current = &item
	p.PlaybackID = id
	p.ClockBarrier = time.Now()
	p.PlaybackBegan = p.ClockBarrier
	p.Position = position
	p.Updated = p.ClockBarrier
	p.Paused = false
	p.Touch()
}

// RetryEarlyEnd permits one restart when a long track terminates shortly
// after starting. It avoids endless retries for an unavailable source.
func (p *Player) IsEarlyEnd(now time.Time) bool {
	return p.Current != nil && !p.Current.Track.Info.IsStream && p.Current.Track.Info.Length >= 30000 &&
		!p.PlaybackBegan.IsZero() && now.Sub(p.PlaybackBegan) <= 10*time.Second &&
		p.PositionNow(now) < p.Current.Track.Info.Length-10000
}

func (p *Player) RetryEarlyEnd(ctx context.Context, ll Transport, guild string, now time.Time) (bool, error) {
	if !p.IsEarlyEnd(now) || p.EarlyRetries >= 1 {
		return false, nil
	}
	item := *p.Current
	if err := p.Start(ctx, ll, guild, item, 0); err != nil {
		return false, err
	}
	p.EarlyRetries = 1
	return true, nil
}
func (p *Player) Pause(ctx context.Context, ll Transport, guild string, paused bool) error {
	if p.Current == nil || p.PendingEnd != "" {
		return errors.New("nothing is playing")
	}
	if err := ll.Update(ctx, guild, map[string]any{"paused": paused}); err != nil {
		return err
	}
	p.Position = p.PositionNow(time.Now())
	p.Updated = time.Now()
	p.ClockBarrier = p.Updated
	p.AtEndSince = time.Time{}
	p.ProbeInFlight = false
	p.Paused = paused
	p.Touch()
	return nil
}
func (p *Player) Seek(ctx context.Context, ll Transport, guild string, pos int64) error {
	if p.Current == nil || p.PendingEnd != "" || !p.Current.Track.Info.IsSeekable || pos < 0 || pos > p.Current.Track.Info.Length {
		return errors.New("invalid seek position")
	}
	if err := ll.Update(ctx, guild, map[string]any{"position": pos}); err != nil {
		return err
	}
	p.Position = pos
	p.Updated = time.Now()
	p.ClockBarrier = p.Updated
	p.LastRemoteTime = 0
	p.AtEndSince = time.Time{}
	p.NextProbeAt = time.Time{}
	p.ProbeInFlight = false
	p.LyricIndex = -2
	p.Touch()
	return nil
}

type Transition string

const (
	Finished Transition = "finished"
	Failed   Transition = "loadFailed"
	Skip     Transition = "skip"
)

// Advance plans the next state before issuing the remote update. The queue
// and history are committed only after that update succeeds.
func (p *Player) Advance(ctx context.Context, ll Transport, guild string, cause Transition, recommendation *Item) error {
	if p.Current == nil {
		return nil
	}
	previous := *p.Current
	var next *Item
	queue := append([]Item(nil), p.Queue...)
	switch {
	case cause == Finished && p.Loop == "track":
		next = &previous
	case cause == Finished && p.Loop == "queue":
		queue = append(queue, previous)
		next = &queue[0]
		queue = queue[1:]
	case len(queue) > 0:
		next = &queue[0]
		queue = queue[1:]
	case cause != Failed && p.Autoplay && recommendation != nil:
		next = recommendation
	}
	if next == nil {
		if cause == Skip || cause == Failed {
			if err := ll.Update(ctx, guild, map[string]any{"track": map[string]any{"encoded": nil}}); err != nil {
				return err
			}
		}
		p.resetPlayback()
		p.Current = nil
		p.Position = 0
		p.Paused = false
		p.LyricsActive = false
		if cause != Failed {
			p.Remember(previous)
		}
		p.Touch()
		return nil
	}
	if err := p.Start(ctx, ll, guild, *next, 0); err != nil {
		return err
	}
	p.Queue = queue
	if cause != Failed && !(cause == Finished && p.Loop == "track") {
		p.Remember(previous)
	}
	return nil
}

// MarkEnded prevents the UI and lyric clock from continuing while a failed
// transition is retried. Only matching playback events may call it.
func (p *Player) MarkEnded(reason string) {
	p.PendingEnd = reason
	p.Started = false
	p.Paused = false
	if p.Current != nil && !p.Current.Track.Info.IsStream {
		p.Position = p.Current.Track.Info.Length
	}
	p.Updated = time.Now()
	p.InvalidateLyrics()
	p.Votes = nil
	p.VoteActivity = time.Time{}
}

// ApplyUpdate rejects updates from before the last command or before the
// matching TrackStartEvent. Lavalink playerUpdate has no track identifier.
func (p *Player) ApplyUpdate(position, remoteTime int64, received time.Time) {
	if p.Current == nil || !p.Started || p.Paused || p.PendingEnd != "" ||
		received.Before(p.ClockBarrier) || (remoteTime > 0 && remoteTime < p.LastRemoteTime) {
		return
	}
	p.Position = position
	p.Updated = received
	if remoteTime > 0 {
		p.LastRemoteTime = remoteTime
	}
}

func (p *Player) MatchesEvent(t lavalink.Track) bool {
	return p.Current != nil && t.UserData != nil && t.UserData.PlaybackID != "" &&
		t.UserData.PlaybackID == p.PlaybackID && t.Encoded == p.Current.Track.Encoded
}

// Probe only after the estimated end has been reached for several seconds.
func (p *Player) NeedsProbe(now time.Time) bool {
	if p.Current == nil || p.Paused || p.PendingEnd != "" || p.Current.Track.Info.IsStream ||
		p.Current.Track.Info.Length <= 0 || p.PositionNow(now) < p.Current.Track.Info.Length {
		p.AtEndSince = time.Time{}
		return false
	}
	if p.AtEndSince.IsZero() {
		p.AtEndSince = now
	}
	return !p.ProbeInFlight && now.Sub(p.AtEndSince) >= 8*time.Second && !now.Before(p.NextProbeAt)
}

func (p *Player) Previous(ctx context.Context, ll Transport, guild string) error {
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
func (p *Player) Stop(ctx context.Context, ll Transport, guild string) error {
	if err := ll.Update(ctx, guild, map[string]any{"track": map[string]any{"encoded": nil}}); err != nil {
		return err
	}
	p.resetPlayback()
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
func (m *Manager) Find(id string) *Player {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.players[id]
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
