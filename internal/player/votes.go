package player

import "time"

const VoteTTL = 60 * time.Second

type VoteResult struct {
	Accepted, Passed, Duplicate, Requester bool
	Count, Required                        int
}

// RecountVotes removes departed listeners and expires inactive votes.
// Callers hold Mu and provide a complete, verified listener set.
func (p *Player) RecountVotes(eligible map[string]bool, now time.Time) VoteResult {
	if !p.VoteActivity.IsZero() && now.Sub(p.VoteActivity) >= VoteTTL {
		p.Votes = nil
		p.VoteActivity = time.Time{}
	}
	for id := range p.Votes {
		if !eligible[id] {
			delete(p.Votes, id)
		}
	}
	required := len(eligible)/2 + 1
	return VoteResult{Count: len(p.Votes), Required: required,
		Passed: len(eligible) > 0 && len(p.Votes) >= required}
}

func (p *Player) VoteSkip(id string, eligible map[string]bool, now time.Time, privileged bool) VoteResult {
	r := p.RecountVotes(eligible, now)
	if p.Current == nil || p.PendingEnd != "" || !eligible[id] {
		return r
	}
	r.Accepted = true
	if privileged {
		r.Passed = true
		return r
	}
	if p.Current.RequesterID != "" && p.Current.RequesterID == id {
		r.Passed, r.Requester = true, true
		return r
	}
	if p.Votes[id] {
		r.Duplicate = true
		return r
	}
	if p.Votes == nil {
		p.Votes = make(map[string]bool)
	}
	p.Votes[id] = true
	p.VoteActivity = now
	r.Count = len(p.Votes)
	r.Passed = r.Count >= r.Required
	return r
}
