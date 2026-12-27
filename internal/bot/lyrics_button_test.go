package bot

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

type fixtureLyricsStore struct{}

func (fixtureLyricsStore) LyricsPermission(context.Context, string, string) (bool, bool, error) {
	return true, true, nil
}
func (fixtureLyricsStore) ProvidedLyrics(context.Context, string) (string, error) {
	return "[00:00.00]Paper sails cross the quiet lake\n[00:05.00]A lantern marks the shore", nil
}

type discordFixtureTransport struct {
	sends atomic.Int32
	sent  chan struct{}
}

func (f *discordFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	body := `{"id":"message"}`
	status := http.StatusOK
	if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/interactions/") {
		status = http.StatusNoContent
		body = ""
	} else if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/channels/channel/messages") {
		f.sends.Add(1)
		select {
		case f.sent <- struct{}{}:
		default:
		}
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestLyricsButtonOpensWithoutPriorCommand(t *testing.T) {
	s, err := discordgo.New("Bot fixture")
	if err != nil {
		t.Fatal(err)
	}
	transport := &discordFixtureTransport{sent: make(chan struct{}, 2)}
	s.Client = &http.Client{Transport: transport}
	b := &Bot{ctx: context.Background(), session: s, players: player.NewManager(), lyricStore: fixtureLyricsStore{}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	p := b.players.Get("guild")
	p.Initialized = true
	p.MessageID = "player-message"
	p.Current = &player.Item{Track: lavalink.Track{Encoded: "fixture", Info: lavalink.Info{Identifier: "fixture", SourceName: "fixture", Title: "Paper Sails", Length: 10000}}}
	p.Updated = time.Now()
	click := func() {
		b.interaction(s, &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
			ID: "interaction", AppID: "app", Token: "fixture", GuildID: "guild", ChannelID: "channel",
			Type: discordgo.InteractionMessageComponent, Data: discordgo.MessageComponentInteractionData{CustomID: "nimo:lyrics"},
			Message: &discordgo.Message{ID: "player-message"},
			Member:  &discordgo.Member{User: &discordgo.User{ID: "listener"}},
		}})
	}
	click()
	select {
	case <-transport.sent:
	case <-time.After(3 * time.Second):
		t.Fatal("lyrics button did not send a lyrics interface")
	}
	// The worker holds the player lock while sending. A second click must
	// reuse that session rather than creating another message or worker.
	click()
	p.Mu.Lock()
	defer p.Mu.Unlock()
	if p.Lyrics == nil || p.LyricsMessage != "message" || transport.sends.Load() != 1 {
		t.Fatalf("lyrics session not reused: sends=%d message=%q", transport.sends.Load(), p.LyricsMessage)
	}
}

func TestOutdatedStopButtonCannotStopNewTrack(t *testing.T) {
	s, err := discordgo.New("Bot fixture")
	if err != nil {
		t.Fatal(err)
	}
	s.Client = &http.Client{Transport: &discordFixtureTransport{sent: make(chan struct{}, 1)}}
	b := &Bot{ctx: context.Background(), session: s, players: player.NewManager()}
	p := b.players.Get("guild")
	p.Initialized = true
	p.MessageID = "new-player"
	p.Current = &player.Item{Track: lavalink.Track{Encoded: "new-track"}}
	b.interaction(s, &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		ID: "interaction", AppID: "app", Token: "fixture", GuildID: "guild", ChannelID: "channel",
		Type: discordgo.InteractionMessageComponent, Data: discordgo.MessageComponentInteractionData{CustomID: "nimo:stop"},
		Message: &discordgo.Message{ID: "old-player"}, Member: &discordgo.Member{User: &discordgo.User{ID: "listener"}},
	}})
	if p.Current == nil || p.Current.Track.Encoded != "new-track" {
		t.Fatal("old stop button changed the new track")
	}
}
