package player

import (
	"testing"
	"time"
)

func TestRequesterInstantSkip(t *testing.T) {
	p := New()
	item := fixtureItem("a")
	p.Current = &item
	r := p.VoteSkip("requester", map[string]bool{"requester": true, "one": true, "two": true}, time.Now(), false)
	if !r.Accepted || !r.Passed || !r.Requester {
		t.Fatal(r)
	}
	if r = p.VoteSkip("outsider", map[string]bool{"one": true}, time.Now(), false); r.Accepted {
		t.Fatal(r)
	}
}

func TestMajorityDuplicateDepartureAndExpiry(t *testing.T) {
	p := New()
	item := fixtureItem("a")
	p.Current = &item
	now := time.Now()
	eligible := map[string]bool{"one": true, "two": true, "three": true, "four": true}
	if r := p.VoteSkip("one", eligible, now, false); r.Count != 1 || r.Required != 3 || r.Passed {
		t.Fatal(r)
	}
	if r := p.VoteSkip("one", eligible, now.Add(time.Second), false); !r.Duplicate || r.Count != 1 {
		t.Fatal(r)
	}
	if r := p.VoteSkip("two", eligible, now.Add(2*time.Second), false); r.Count != 2 || r.Passed {
		t.Fatal(r)
	}
	delete(eligible, "four")
	if r := p.RecountVotes(eligible, now.Add(3*time.Second)); !r.Passed || r.Required != 2 {
		t.Fatal(r)
	}
	delete(eligible, "two")
	if r := p.RecountVotes(eligible, now.Add(4*time.Second)); r.Count != 1 || r.Passed {
		t.Fatal(r)
	}
	if r := p.RecountVotes(eligible, now.Add(2*time.Second+VoteTTL)); r.Count != 0 || r.Passed {
		t.Fatal(r)
	}
}

func TestTrackChangeResetsVotes(t *testing.T) {
	p := New()
	ll := &recordingTransport{}
	item := fixtureItem("a")
	p.Current = &item
	p.VoteSkip("one", map[string]bool{"one": true, "two": true, "three": true}, time.Now(), false)
	if err := p.Start(t.Context(), ll, "g", fixtureItem("b"), 0); err != nil {
		t.Fatal(err)
	}
	if len(p.Votes) != 0 || !p.VoteActivity.IsZero() {
		t.Fatal("votes survived track change")
	}
}

func TestPrivilegedSkipRequiresVoiceMembership(t *testing.T) {
	p := New()
	item := fixtureItem("a")
	p.Current = &item
	listeners := map[string]bool{"dj": true, "one": true, "two": true}
	if r := p.VoteSkip("dj", listeners, time.Now(), true); !r.Accepted || !r.Passed || len(p.Votes) != 0 {
		t.Fatal(r)
	}
	if r := p.VoteSkip("outside", listeners, time.Now(), true); r.Accepted || r.Passed {
		t.Fatal(r)
	}
	if r := p.VoteSkip("one", listeners, time.Now(), false); r.Passed || r.Count != 1 {
		t.Fatal(r)
	}
}
