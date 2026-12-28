package player

import "testing"

func TestInsertQueueOrder(t *testing.T) {
	p := New()
	p.Queue = []Item{fixtureItem("a"), fixtureItem("d")}
	if err := p.Insert(2, fixtureItem("b"), fixtureItem("c")); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"a", "b", "c", "d"} {
		if p.Queue[i].Track.Encoded != want {
			t.Fatal("queue order changed", i)
		}
	}
	if err := p.Insert(0, fixtureItem("invalid")); err == nil || len(p.Queue) != 4 {
		t.Fatal("invalid insert changed queue")
	}
	if err := p.Insert(6, fixtureItem("invalid")); err == nil || len(p.Queue) != 4 {
		t.Fatal("out-of-range insert changed queue")
	}
	if err := p.Insert(1, p.Queue[2:3]...); err != nil || p.Queue[0].Track.Encoded != "c" || p.Queue[3].Track.Encoded != "c" {
		t.Fatal("aliased insert failed")
	}
}

func TestInsertQueueLimitIsAtomic(t *testing.T) {
	p := New()
	p.Queue = make([]Item, 200)
	p.Queue[0] = fixtureItem("first")
	if err := p.Insert(1, fixtureItem("overflow")); err == nil || len(p.Queue) != 200 || p.Queue[0].Track.Encoded != "first" {
		t.Fatal("overflow mutated queue")
	}
}
