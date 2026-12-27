package player

import (
	"sync"
	"testing"
	"time"

	"github.com/nimolyrics/nimolyrics/internal/lavalink"
)

func TestQueueLimitsAndClock(t *testing.T) {
	p := New()
	item := Item{Track: lavalink.Track{Encoded: "fixture", Info: lavalink.Info{Identifier: "1", SourceName: "test", Length: 10000}}}
	for i := 0; i < 200; i++ {
		if e := p.Enqueue(item); e != nil {
			t.Fatal(e)
		}
	}
	if p.Enqueue(item) == nil {
		t.Fatal("queue limit not enforced")
	}
	if !p.Contains(item.Track) {
		t.Fatal("duplicate not detected")
	}
	p.Current = &item
	p.Position = 1000
	p.Updated = time.Now().Add(-2 * time.Second)
	if pos := p.PositionNow(time.Now()); pos < 2900 || pos > 4000 {
		t.Fatal(pos)
	}
	p.Paused = true
	if p.PositionNow(time.Now()) != 1000 {
		t.Fatal("paused clock advanced")
	}
}
func TestManagerConcurrent(t *testing.T) {
	m := NewManager()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); p := m.Get("guild"); p.Mu.Lock(); p.Touch(); p.Mu.Unlock() }()
	}
	wg.Wait()
	if len(m.All()) != 1 {
		t.Fatal("duplicate player")
	}
}
