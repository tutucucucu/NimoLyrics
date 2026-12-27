package player

import (
	"runtime"
	"testing"
	"time"

	"github.com/nimolyrics/nimolyrics/internal/lavalink"
)

// A synthetic workload with 100 guilds and 20 queued tracks per guild.
func BenchmarkGuildState(b *testing.B) {
	m := NewManager()
	for i := 0; i < 100; i++ {
		p := m.Get(string(rune(1000 + i)))
		item := Item{Track: lavalink.Track{Encoded: "fixture", Info: lavalink.Info{Title: "Paper Sails", Author: "Fixture", Length: 120000}}}
		_ = p.Enqueue(makeItems(item, 20)...)
		p.Current = &item
		p.Updated = time.Now()
	}
	runtime.GC()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := m.Get(string(rune(1000 + i%100)))
		p.Mu.Lock()
		_ = p.PositionNow(time.Now())
		p.Mu.Unlock()
	}
	b.StopTimer()
	b.ReportMetric(float64(mem.HeapAlloc), "heap-bytes")
	runtime.KeepAlive(m)
}
func makeItems(item Item, n int) []Item {
	out := make([]Item, n)
	for i := range out {
		out[i] = item
	}
	return out
}
