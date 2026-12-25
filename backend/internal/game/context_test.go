package game

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/VincentZhao12/secret-hitler/backend/internal/models"
)

func TestAgentFloorAndMemory(t *testing.T) {
	m, _ := NewMatch([5]string{"a", "b", "c", "d", "e"}, 0)
	s := &m.g.state
	s.PresidentIndex = 0
	s.Deck[0], s.Deck[1], s.Deck[2] = models.CardLiberal, models.CardFascist, models.CardLiberal
	name := func(i int) string { return s.Players[i].Username }
	act := func(d Decision) {
		t.Helper()
		if err := m.ApplyAgent(m.Prompt(), d); err != nil {
			t.Fatal(err)
		}
		if m.View().Trace != nil || m.View().Questions != nil {
			t.Fatal("trace leaked")
		}
	}
	facts := func() map[string]any {
		p := m.Prompt()
		var f map[string]any
		if err := json.Unmarshal([]byte(p[strings.LastIndex(p, "\n")+1:]), &f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	act(Decision{Choice: name(1), Line: "First promise. " + name(4) + ", why?", Beliefs: map[string]string{name(4): "suspect"}})
	if facts()["your_beliefs"] != nil {
		t.Fatal("belief leaked")
	}
	act(Decision{Choice: "pass"})
	act(Decision{Choice: "pass"})
	if !strings.Contains(m.Prompt(), "suspect\"}") {
		t.Fatal("belief lost")
	}
	act(Decision{Choice: "pass"})
	if m.next().Seat != 4 || m.next().Task != "Discuss" {
		t.Fatal("no reply")
	}
	act(Decision{Choice: "speak", Line: "Public reply", Answers: []int{1}})
	if m.questions[0].Status != "answered" || m.questions[0].Opportunities != 1 {
		t.Fatal(m.questions)
	}
	for i := 0; i < 5; i++ {
		if strings.Contains(m.Prompt(), "\"Ballots\"") {
			t.Fatal("pending votes leaked")
		}
		act(Decision{Choice: "yes"})
	}
	if !strings.Contains(m.Prompt(), "\"Ballots\"") {
		t.Fatal("missing completed votes")
	}
	act(Decision{Choice: "fascist"})
	act(Decision{Choice: "liberal"})
	f := facts()
	if f["president"] != name(0) || f["nominee"] != name(1) || f["next_president_if_alive"] != name(1) || m.View().President != 0 || f["stage"] != "policy debrief" {
		t.Fatal("wrong government", f)
	}
	act(Decision{Choice: "speak", Declaration: "0", Line: "Two blues. " + name(3) + ", thoughts?"})
	act(Decision{Choice: "pass"})
	if m.next().Seat != 3 || m.next().Declaration != "" {
		t.Fatal("outsider gets officer claim")
	}
	act(Decision{Choice: "speak", Declaration: "2", Line: "OK"})
	if len(m.audit[0].Claims) != 1 || m.round != 2 || m.next().Seat != 1 {
		t.Fatal("wrong debrief boundary")
	}
	for range 40 {
		m.g.announce("another event")
	}
	if !strings.Contains(m.Prompt(), "First promise") || !strings.Contains(m.Prompt(), "Two blues") {
		t.Fatal("older evidence lost")
	}
	s.Players[2].IsExecuted = true
	if facts()["next_president_if_alive"] != name(3) {
		t.Fatal("rotation")
	}
}
func TestReplyLimit(t *testing.T) {
	m, _ := NewMatch([5]string{"a", "b", "c", "d", "e"}, 0)
	s := &m.g.state
	s.PresidentIndex = 0
	if err := m.Apply(Decision{Choice: s.Players[1].Username}); err != nil {
		t.Fatal(err)
	}
	for n := 0; m.next().Task == "Discuss"; n++ {
		if n >= 8 {
			t.Fatal("unbounded replies")
		}
		who := s.Players[(m.next().Seat+1)%5].Username
		if err := m.Apply(Decision{Choice: "speak", Line: "Fresh seats?", Ask: who}); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.repeated()) == 0 || m.next().Task != "Vote" {
		t.Fatal("repetition or ballot missing")
	}
}

func TestRetrySamePosition(t *testing.T) {
	m, _ := NewMatch([5]string{"a", "b", "c", "d", "e"}, 0)
	legal := m.next().Options[0]
	for _, bad := range []Decision{{Choice: "illegal"}, {Choice: legal, Line: strings.Repeat("x", 1001)}, {Choice: legal, Remember: strings.Repeat("x", 501)}} {
		if m.ApplyAgent(m.Prompt(), bad) == nil || m.Revision != 0 || len(m.audit) != 0 {
			t.Fatal("invalid move committed")
		}
		if !strings.Contains(m.Prompt(), "Previous attempt rejected") {
			t.Fatal("retry lacks feedback")
		}
	}
	if err := m.ApplyAgent(m.Prompt(), Decision{Choice: legal, Line: strings.Repeat("é", 501)}); err != nil {
		t.Fatal(err)
	}
	if len(m.trace[0].Rejections) != 3 || strings.Contains(m.Prompt(), "Previous attempt rejected") {
		t.Fatal("incorrect retry attribution")
	}
}

func TestPublicDeductionsOverrideStaleBeliefs(t *testing.T) {
	m, _ := NewMatch([5]string{"a", "b", "c", "d", "e"}, 0)
	s := &m.g.state
	s.PresidentIndex = 0
	s.Board.FascistPolicies = 3
	s.Players[1].Role = models.RoleLiberal
	n := s.Players[1].Username
	gone := s.Players[4].Username
	m.beliefs[0] = map[string]string{n: "possible_hitler", gone: "suspect"}
	apply := func(choice string) {
		t.Helper()
		if err := m.Apply(Decision{Choice: choice, Beliefs: map[string]string{n: "possible_hitler"}}); err != nil {
			t.Fatal(err)
		}
	}
	apply(n)
	for m.next().Task == "Discuss" {
		apply("pass")
	}
	if m.ruledOut[1] || m.beliefs[0][n] != "possible_hitler" {
		t.Fatal("cleared on nomination")
	}
	for m.next().Task == "Vote" {
		apply("yes")
	}
	if !m.ruledOut[1] || m.beliefs[0][n] != "uncertain" || !strings.Contains(m.Prompt(), "\"publicly_ruled_out_as_hitler\":[\""+n+"\"") {
		t.Fatal("missed public deduction")
	}
	s.Players[4].IsExecuted = true
	m.reconcileBeliefs()
	if _, ok := m.beliefs[0][gone]; ok {
		t.Fatal("dead player in live beliefs")
	}
}
