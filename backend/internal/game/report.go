package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/VincentZhao12/secret-hitler/backend/internal/models"
)

// Private until GameOver. Store facts at the point of commitment, never model
// scratch notes. Empty fields distinguish skipped steps from a zero-red hand.
type RoundRecord struct {
	President, Nominee            int
	Votes, Pledges, Influence     [5]string
	Deck, Draw, Passed, Remaining []models.Card
	Discards                      [2]models.Card
	Policy, Peek                  models.Card
	Executed                      string
	Lines                         []Statement
	Claims                        []Declaration
}
type Statement struct {
	Seat int
	Text string
}
type Declaration struct {
	Seat, Claimed, Actual int
	Kind, Quote           string
}

func (m *Match) declare(t Turn, d Decision) string {
	r := &m.audit[len(m.audit)-1]
	if t.Declaration == "" {
		return d.Line
	}
	value := strings.ToLower(strings.TrimSpace(d.Declaration))
	if t.Declaration == "Vote pledge" {
		if value != "yes" && value != "no" {
			return d.Line
		}
		r.Pledges[t.Seat] = value
		return d.Line + " [Pledge: " + value + "]"
	}
	hand := r.Draw
	if t.Declaration == "Two received" {
		hand = r.Passed
	}
	claim, err := strconv.Atoi(value)
	if err != nil || claim < 0 || claim > len(hand) {
		return d.Line
	}
	actual := 0
	for _, card := range hand {
		if card == models.CardFascist {
			actual++
		}
	}
	r.Claims = append(r.Claims, Declaration{Seat: t.Seat, Claimed: claim, Actual: actual, Kind: t.Declaration, Quote: d.Line})
	return fmt.Sprintf("%s [%s: %d red, %d blue]", d.Line, t.Declaration, claim, len(hand)-claim)
}

func (m *Match) recordMove(t Turn, d Decision, before models.GameState, target int) {
	if t.Task == "Nominate" {
		m.audit = append(m.audit, RoundRecord{President: t.Seat, Nominee: target, Deck: slices.Clone(before.Deck)})
	}
	r := &m.audit[len(m.audit)-1]
	after := m.g.state
	r.Remaining = slices.Clone(after.Deck)
	switch t.Task {
	case "Vote":
		r.Votes[t.Seat] = d.Choice
		for _, line := range r.Lines {
			name := before.Players[line.Seat].Username
			if line.Seat != t.Seat && name == d.InfluencedBy {
				r.Influence[t.Seat] = name
			}
		}
	case "Discard":
		if before.Phase == models.Legislation1 {
			r.Draw = before.PeekedCards
			r.Discards[0] = models.Card(d.Choice)
		} else {
			r.Passed = before.PeekedCards
			r.Discards[1] = models.Card(d.Choice)
		}
	case "Peek":
		r.Peek = before.PeekedCards[0]
	case "Execute":
		r.Executed = d.Choice
	}
	if after.Board.FascistPolicies > before.Board.FascistPolicies {
		r.Policy = models.CardFascist
	}
	if after.Board.LiberalPolicies > before.Board.LiberalPolicies {
		r.Policy = models.CardLiberal
	}
}
