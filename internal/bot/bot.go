package bot

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/nimolyrics/nimolyrics/internal/commands"
	"github.com/nimolyrics/nimolyrics/internal/config"
	"github.com/nimolyrics/nimolyrics/internal/database"
	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/lyrics"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

type voiceSlot struct {
	v       lavalink.Voice
	changed chan struct{}
}
type lyricsStore interface {
	LyricsPermission(context.Context, string, string) (bool, bool, error)
	ProvidedLyrics(context.Context, string) (string, error)
}
type Bot struct {
	cfg         config.Config
	log         *slog.Logger
	db          *database.DB
	ll          *lavalink.Client
	lyrics      *lyrics.Engine
	lyricStore  lyricsStore
	players     *player.Manager
	session     *discordgo.Session
	ctx         context.Context
	cancel      context.CancelFunc
	once        sync.Once
	voiceMu     sync.Mutex
	voices      map[string]*voiceSlot
	autoSlots   chan struct{}
	botID       string
	readyCount  int
	eventMu     sync.Mutex
	eventQueues map[string]chan queuedEvent
	searchMu    sync.Mutex
	searches    map[string]searchRequest
}

func New(ctx context.Context, c config.Config, db *database.DB, log *slog.Logger) (*Bot, error) {
	s, e := discordgo.New("Bot " + c.Token)
	if e != nil {
		return nil, errors.New("discord session initialization failed")
	}
	s.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildVoiceStates
	enabled := map[lyrics.Provider]bool{lyrics.Better: c.LyricsProviders["better"], lyrics.Unison: c.LyricsProviders["unison"], lyrics.QQ: c.LyricsProviders["qq"], lyrics.LRCLIB: c.LyricsProviders["lrclib"]}
	child, cancel := context.WithCancel(ctx)
	b := &Bot{cfg: c, log: log, db: db, lyricStore: db, ll: lavalink.New(c.Nodes, log), lyrics: lyrics.NewEngine(enabled, c.BetterKey), players: player.NewManager(), session: s, ctx: child, cancel: cancel, voices: map[string]*voiceSlot{}, autoSlots: make(chan struct{}, 2), eventQueues: make(map[string]chan queuedEvent)}
	s.AddHandler(b.ready)
	s.AddHandler(b.voiceState)
	s.AddHandler(b.voiceServer)
	s.AddHandler(b.interaction)
	return b, nil
}
func (b *Bot) Start() error {
	if e := b.session.Open(); e != nil {
		return errors.New("discord gateway connection failed")
	}
	go b.maintenance()
	return nil
}
func (b *Bot) Ready() bool { return b.ll.Ready() }
func (b *Bot) Close() {
	b.cancel()
	for g, p := range b.players.All() {
		p.Mu.Lock()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		b.persist(ctx, g, p)
		_ = b.ll.Destroy(ctx, g)
		cancel()
		p.Mu.Unlock()
	}
	_ = b.session.Close()
}
func (b *Bot) ready(s *discordgo.Session, r *discordgo.Ready) {
	if r.User == nil {
		return
	}
	b.voiceMu.Lock()
	b.botID = r.User.ID
	b.readyCount++
	reconnected := b.readyCount > 1
	b.voiceMu.Unlock()
	if reconnected {
		go b.rejoinVoices()
	}
	b.once.Do(func() {
		go b.ll.Run(b.ctx, r.User.ID, b.restore, b.dispatchEvent)
		go b.syncCommands(s, r.User.ID)
	})
	b.log.Info("discord gateway ready")
}

func (b *Bot) syncCommands(s *discordgo.Session, appID string) {
	delay := 5 * time.Second
	for b.ctx.Err() == nil {
		result, err := commands.Sync(s, appID, b.cfg.GuildID, commands.Definitions())
		if err == nil {
			b.log.Info("discord commands synchronized", "created", result.Created, "updated", result.Updated, "unchanged", result.Unchanged)
			return
		}
		b.log.Warn("command synchronization failed", "retry_in", delay.String())
		timer := time.NewTimer(delay)
		select {
		case <-b.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if delay < time.Minute {
			delay *= 2
			if delay > time.Minute {
				delay = time.Minute
			}
		}
	}
}
func (b *Bot) voiceState(_ *discordgo.Session, e *discordgo.VoiceStateUpdate) {
	if e.VoiceState == nil {
		return
	}
	if e.BeforeUpdate == nil || e.BeforeUpdate.ChannelID != e.ChannelID {
		go b.recheckVotes(e.GuildID)
	}
	b.voiceMu.Lock()
	defer b.voiceMu.Unlock()
	if e.UserID != b.botID {
		return
	}
	slot := b.voices[e.GuildID]
	if slot == nil {
		slot = &voiceSlot{changed: make(chan struct{}, 1)}
		b.voices[e.GuildID] = slot
	}
	slot.v.SessionID = e.SessionID
	slot.v.ChannelID = e.ChannelID
	if e.ChannelID == "" {
		slot.v = lavalink.Voice{}
	}
	select {
	case slot.changed <- struct{}{}:
	default:
	}
	go b.syncVoice(e.GuildID)
}
func (b *Bot) voiceServer(_ *discordgo.Session, e *discordgo.VoiceServerUpdate) {
	b.voiceMu.Lock()
	defer b.voiceMu.Unlock()
	slot := b.voices[e.GuildID]
	if slot == nil {
		slot = &voiceSlot{changed: make(chan struct{}, 1)}
		b.voices[e.GuildID] = slot
	}
	slot.v.Token = e.Token
	slot.v.Endpoint = e.Endpoint
	select {
	case slot.changed <- struct{}{}:
	default:
	}
	go b.syncVoice(e.GuildID)
}

// Discord can rotate a voice server independently of the Lavalink connection.
func (b *Bot) syncVoice(g string) {
	p := b.players.Get(g)
	p.Mu.Lock()
	defer p.Mu.Unlock()
	b.voiceMu.Lock()
	slot := b.voices[g]
	var v lavalink.Voice
	if slot != nil {
		v = slot.v
	}
	b.voiceMu.Unlock()
	if p.VoiceChannel == "" {
		return
	}
	if v.ChannelID == "" {
		ctx, cancel := context.WithTimeout(b.ctx, 5*time.Second)
		defer cancel()
		_ = b.ll.Destroy(ctx, g)
		if p.Current != nil {
			p.Queue = append([]player.Item{*p.Current}, p.Queue...)
			if len(p.Queue) > 200 {
				p.Queue = p.Queue[:200]
			}
		}
		p.ClearPlayback()
		p.VoiceChannel = ""
		p.Voice = lavalink.Voice{}
		b.persist(ctx, g, p)
		return
	}
	if v.ChannelID != p.VoiceChannel || v.SessionID == "" || v.Token == "" || v.Endpoint == "" || v == p.Voice {
		return
	}
	ctx, cancel := context.WithTimeout(b.ctx, 10*time.Second)
	defer cancel()
	p.Voice = v
	_ = b.ll.Update(ctx, g, map[string]any{"voice": v})
}

// ensureVoice is called with the guild player locked.
func (b *Bot) ensureVoice(ctx context.Context, g, ch string, p *player.Player) error {
	if p.VoiceChannel == ch {
		return nil
	}
	if p.VoiceChannel != "" {
		return errors.New("join the bot's voice channel first")
	}
	v, e := b.join(ctx, g, ch)
	if e != nil {
		return e
	}
	if e = b.ll.Update(ctx, g, map[string]any{"voice": v}); e != nil {
		_ = b.session.ChannelVoiceJoinManual(g, "", false, true)
		return e
	}
	p.Voice = v
	p.VoiceChannel = ch
	return nil
}

func (b *Bot) rejoinVoices() {
	for g, p := range b.players.All() {
		p.Mu.Lock()
		if p.VoiceChannel != "" {
			ctx, cancel := context.WithTimeout(b.ctx, 20*time.Second)
			if v, e := b.join(ctx, g, p.VoiceChannel); e == nil {
				p.Voice = v
				_ = b.ll.Update(ctx, g, map[string]any{"voice": v})
			}
			cancel()
		}
		p.Mu.Unlock()
	}
}
func (b *Bot) join(ctx context.Context, g, ch string) (lavalink.Voice, error) {
	b.voiceMu.Lock()
	slot := &voiceSlot{changed: make(chan struct{}, 1)}
	b.voices[g] = slot
	b.voiceMu.Unlock()
	if e := b.session.ChannelVoiceJoinManual(g, ch, false, true); e != nil {
		return lavalink.Voice{}, errors.New("voice join failed")
	}
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	for {
		b.voiceMu.Lock()
		v := slot.v
		b.voiceMu.Unlock()
		if v.ChannelID == ch && v.SessionID != "" && v.Token != "" && v.Endpoint != "" {
			return v, nil
		}
		select {
		case <-ctx.Done():
			return lavalink.Voice{}, ctx.Err()
		case <-timer.C:
			return lavalink.Voice{}, errors.New("voice handshake timed out")
		case <-slot.changed:
		}
	}
}
func (b *Bot) get(ctx context.Context, g string) (*player.Player, error) {
	p := b.players.Get(g)
	p.Mu.Lock()
	defer p.Mu.Unlock()
	if p.Initialized {
		return p, nil
	}
	s, e := b.db.Settings(ctx, g)
	if e != nil {
		return nil, errors.New("settings unavailable")
	}
	q, e := b.db.Queue(ctx, g)
	if e != nil {
		return nil, errors.New("queue unavailable")
	}
	p.Volume = s.Volume
	p.Autoplay = s.Autoplay
	p.StayConnected = s.StayConnected
	p.SettingsRoles = s.DJRoles
	p.Queue = q
	if len(p.Queue) > 200 {
		p.Queue = p.Queue[:200]
	}
	p.Initialized = true
	return p, nil
}
func (b *Bot) persist(ctx context.Context, g string, p *player.Player) {
	items := make([]player.Item, 0, len(p.Queue)+1)
	if p.Current != nil {
		items = append(items, *p.Current)
	}
	items = append(items, p.Queue...)
	if e := b.db.SaveQueue(ctx, g, items); e != nil {
		b.log.Warn("queue persistence failed", "guild", g)
	}
}
func (b *Bot) restore() {
	for g, p := range b.players.All() {
		p.Mu.Lock()
		if p.VoiceChannel != "" && p.Voice.SessionID != "" {
			ctx, cancel := context.WithTimeout(b.ctx, 15*time.Second)
			if e := b.ll.Update(ctx, g, map[string]any{"voice": p.Voice}); e == nil && p.Current != nil {
				pos := p.PositionNow(time.Now())
				item := *p.Current
				paused := p.Paused
				if p.Start(ctx, b.ll, g, item, pos) == nil && paused {
					_ = p.Pause(ctx, b.ll, g, true)
				}
			}
			cancel()
		}
		p.Mu.Unlock()
	}
}
