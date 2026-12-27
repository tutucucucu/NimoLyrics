package player

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/lyrics"
)

type recordingTransport struct {
	calls []map[string]any
	fail  bool
}

// Simulates a server accepting a PATCH before the HTTP response is lost.
type lostResponseTransport struct {
	updates int
	remote  lavalink.RemotePlayer
}

func (f *lostResponseTransport) Update(_ context.Context, _ string, body any) error {
	f.updates++
	data := body.(map[string]any)["track"].(map[string]any)
	userData := data["userData"].(lavalink.TrackUserData)
	track := lavalink.Track{Encoded: data["encoded"].(string), UserData: &userData}
	f.remote.Track = &track
	return errors.New("response lost")
}

func (f *lostResponseTransport) Player(context.Context, string) (lavalink.RemotePlayer, error) {
	return f.remote, nil
}

func TestStartReconcilesLostResponse(t *testing.T) {
	p := New()
	ll := &lostResponseTransport{}
	if err := p.Start(context.Background(), ll, "g", fixtureItem("a"), 0); err != nil {
		t.Fatal(err)
	}
	if ll.updates != 1 || !p.Started || !p.MatchesEvent(*ll.remote.Track) {
		t.Fatal("accepted update was not reconciled")
	}
}

func TestEarlyEndRetriesOnlyOnceAndPreservesQueue(t *testing.T) {
	p := New()
	ll := &recordingTransport{}
	item := fixtureItem("a")
	item.Track.Info.Length = 180000
	if err := p.Start(t.Context(), ll, "g", item, 0); err != nil {
		t.Fatal(err)
	}
	p.Queue = []Item{fixtureItem("b")}
	old := eventTrack(p)
	retried, err := p.RetryEarlyEnd(t.Context(), ll, "g", p.PlaybackBegan.Add(2*time.Second))
	if err != nil || !retried || p.MatchesEvent(old) || len(p.Queue) != 1 {
		t.Fatal("early end did not restart safely", retried, err)
	}
	retried, err = p.RetryEarlyEnd(t.Context(), ll, "g", p.PlaybackBegan.Add(2*time.Second))
	if err != nil || retried {
		t.Fatal("early end retried more than once", retried, err)
	}
}

func TestSeekNearEndDoesNotRestart(t *testing.T) {
	p := New()
	ll := &recordingTransport{}
	item := fixtureItem("a")
	item.Track.Info.Length = 180000
	if err := p.Start(t.Context(), ll, "g", item, 0); err != nil {
		t.Fatal(err)
	}
	if err := p.Seek(t.Context(), ll, "g", 175000); err != nil {
		t.Fatal(err)
	}
	if p.IsEarlyEnd(time.Now()) {
		t.Fatal("normal end after seeking classified as early")
	}
}

func (f *recordingTransport) Update(_ context.Context, _ string, body any) error {
	f.calls = append(f.calls, body.(map[string]any))
	if f.fail {
		return errors.New("offline")
	}
	return nil
}

func fixtureItem(id string) Item {
	return Item{Track: lavalink.Track{Encoded: id, Info: lavalink.Info{
		Identifier: id, SourceName: "fixture", Title: id, Length: 10000, IsSeekable: true,
	}}, RequesterID: "requester"}
}

func eventTrack(p *Player) lavalink.Track {
	t := p.Current.Track
	t.UserData = &lavalink.TrackUserData{PlaybackID: p.PlaybackID}
	return t
}

func TestNaturalTrackLoopAndStaleEvents(t *testing.T) {
	ctx := context.Background()
	ll := &recordingTransport{}
	p := New()
	p.Loop = "track"
	if err := p.Start(ctx, ll, "g", fixtureItem("a"), 0); err != nil {
		t.Fatal(err)
	}
	p.Queue = []Item{fixtureItem("b")}
	old := eventTrack(p)
	p.MarkEnded("finished")
	if err := p.Advance(ctx, ll, "g", Finished, nil); err != nil {
		t.Fatal(err)
	}
	if p.Current.Track.Encoded != "a" || p.Position != 0 || len(p.Queue) != 1 || p.MatchesEvent(old) {
		t.Fatal("track loop or stale-event protection failed", p.State)
	}
	if !p.MatchesEvent(eventTrack(p)) {
		t.Fatal("new playback not recognized")
	}
}

func TestQueueLoopAndAutomaticNext(t *testing.T) {
	for _, tc := range []struct {
		loop      string
		wantQueue []string
	}{
		{"off", nil}, {"queue", []string{"a"}},
	} {
		t.Run(tc.loop, func(t *testing.T) {
			ctx := context.Background()
			ll := &recordingTransport{}
			p := New()
			p.Loop = tc.loop
			_ = p.Start(ctx, ll, "g", fixtureItem("a"), 0)
			p.Queue = []Item{fixtureItem("b")}
			p.MarkEnded("finished")
			if err := p.Advance(ctx, ll, "g", Finished, nil); err != nil {
				t.Fatal(err)
			}
			if p.Current.Track.Encoded != "b" || len(p.Queue) != len(tc.wantQueue) {
				t.Fatal(p.State)
			}
			for i, id := range tc.wantQueue {
				if p.Queue[i].Track.Encoded != id {
					t.Fatal(p.Queue)
				}
			}
		})
	}
}

func TestAutoplayAndIdle(t *testing.T) {
	ctx := context.Background()
	ll := &recordingTransport{}
	p := New()
	_ = p.Start(ctx, ll, "g", fixtureItem("a"), 0)
	p.Autoplay = true
	next := fixtureItem("recommended")
	p.MarkEnded("finished")
	if err := p.Advance(ctx, ll, "g", Finished, &next); err != nil || p.Current.Track.Encoded != "recommended" {
		t.Fatal(p.State, err)
	}
	p.Autoplay = false
	p.MarkEnded("finished")
	if err := p.Advance(ctx, ll, "g", Finished, nil); err != nil || p.Current != nil || p.Position != 0 || p.PendingEnd != "" {
		t.Fatal("did not become idle", p.State, err)
	}
}

func TestSkipBypassesTrackLoopAndFailurePreservesQueue(t *testing.T) {
	ctx := context.Background()
	ll := &recordingTransport{}
	p := New()
	p.Loop = "track"
	_ = p.Start(ctx, ll, "g", fixtureItem("a"), 0)
	p.Queue = []Item{fixtureItem("b"), fixtureItem("c")}
	ll.fail = true
	if err := p.Advance(ctx, ll, "g", Skip, nil); err == nil || p.Current.Track.Encoded != "a" || len(p.Queue) != 2 {
		t.Fatal("failed transition changed state")
	}
	ll.fail = false
	if err := p.Advance(ctx, ll, "g", Skip, nil); err != nil || p.Current.Track.Encoded != "b" || len(p.Queue) != 1 || p.Queue[0].Track.Encoded != "c" {
		t.Fatal("skip did not bypass loop", p.State, err)
	}
}

func TestLyricsClockSeekLoopAndPause(t *testing.T) {
	ctx := context.Background()
	ll := &recordingTransport{}
	p := New()
	_ = p.Start(ctx, ll, "g", fixtureItem("a"), 0)
	lines := []lyrics.Line{{Start: 0}, {Start: 3000}, {Start: 7000}}
	if err := p.Seek(ctx, ll, "g", 7500); err != nil {
		t.Fatal(err)
	}
	if got := lyrics.Active(lines, p.PositionNow(p.Updated)); got != 2 {
		t.Fatal(got)
	}
	if err := p.Pause(ctx, ll, "g", true); err != nil {
		t.Fatal(err)
	}
	pos := p.PositionNow(time.Now())
	if p.PositionNow(time.Now().Add(time.Minute)) != pos {
		t.Fatal("paused lyrics clock advanced")
	}
	cancelled := make(chan struct{})
	p.LyricCancel = func() { close(cancelled) }
	p.Loop = "track"
	p.MarkEnded("finished")
	if err := p.Advance(ctx, ll, "g", Finished, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-cancelled:
	default:
		t.Fatal("old lyric worker not cancelled")
	}
	if got := lyrics.Active(lines, p.PositionNow(p.Updated)); got != 0 {
		t.Fatal("loop clock", got)
	}
}

func TestPositionUpdatesRejectOldPlaybackAndSeek(t *testing.T) {
	ctx := context.Background()
	ll := &recordingTransport{}
	p := New()
	_ = p.Start(ctx, ll, "g", fixtureItem("a"), 0)
	p.Started = true
	before := p.ClockBarrier.Add(-time.Second)
	_ = p.Seek(ctx, ll, "g", 6000)
	p.ApplyUpdate(100, 10, before)
	if p.Position != 6000 {
		t.Fatal("stale update undid seek")
	}
	p.ApplyUpdate(6200, 20, p.ClockBarrier.Add(time.Second))
	p.ApplyUpdate(200, 19, p.ClockBarrier.Add(2*time.Second))
	if p.Position != 6200 {
		t.Fatal("out-of-order update accepted")
	}
}
