package game

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/VincentZhao12/secret-hitler/backend/internal/messages"
	"github.com/VincentZhao12/secret-hitler/backend/internal/models"
)

// Match wraps a private five-seat game. Only the local operator can advance it.
// A blank first model means a human plays that seat. Observers have no seat.
type Match struct {
	ruledOut               [5]bool
	g                      *Game
	Models                 [5]string
	human                  bool
	notes                  [5][]string
	beliefs                [5]map[string]string
	questions              []Question
	trace                  []Trace
	rejected               []string
	extra                  [5]bool
	audit                  []RoundRecord
	speakers               []int
	round                  int
	Calls, Limit, Revision int
}
type Turn struct {
	Seat        int
	Task        string
	Options     []string
	Cards       []models.Card
	Declaration string
}
type MatchView struct {
	Players                       []models.Player
	Models                        [5]string
	Human                         bool
	Round, Calls, Limit, Revision int
	DeckCount, DiscardCount       int
	Board                         models.Board
	President, Nominee            int
	Phase                         models.GamePhase
	Winner                        models.Team
	History                       []models.ChatEntry
	Turn                          Turn
	Trace                         []Trace       `json:",omitempty"`
	Questions                     []Question    `json:",omitempty"`
	Report                        []RoundRecord `json:",omitempty"`
}

func NewMatch(slugs [5]string, limit int) (*Match, error) {
	return NewCastMatch(slugs, limit, drawNames())
}

func NewCastMatch(slugs [5]string, limit int, names [5]string) (*Match, error) {
	if !validNames(names) {
		return nil, errors.New("Choose five different names from the roster.")
	}
	g, _, err := NewSoloGame(nil)
	if err != nil {
		return nil, err
	}
	// No socket timer or scripted officer claims. The caller drives every move.
	g.solo = false
	m := &Match{g: g, Models: slugs, human: slugs[0] == "", Limit: limit, round: 1}
	if !m.human {
		g.state.Players[0].Username = names[0]
		g.state.Players[0].IsBot = true
	}
	for i := 1; i < 5; i++ {
		g.state.Players[i].Username = names[i]
	}
	g.state.Players[0].IsConnected = true
	return m, nil
}
func (m *Match) next() Turn {
	s := &m.g.state
	if s.Phase == models.GameOver {
		return Turn{Seat: -1, Task: "Game over"}
	}
	if len(m.speakers) > 0 {
		t := Turn{Seat: m.speakers[0], Task: "Discuss", Options: []string{"speak", "pass"}}
		r := m.audit[len(m.audit)-1]
		switch {
		case r.Policy == "":
			t.Declaration = "Vote pledge"
		case r.President == t.Seat:
			t.Declaration = "Three drawn"
		case r.Nominee == t.Seat:
			t.Declaration = "Two received"
		}
		return t
	}
	t := Turn{Seat: s.PresidentIndex}
	switch s.Phase {
	case models.Election:
		t.Task = "Vote"
		t.Options = []string{"yes", "no"}
		for i, p := range s.Players {
			if !p.IsExecuted && s.Votes[i] == models.VotePending {
				t.Seat = i
				break
			}
		}
	case models.Nomination:
		t.Task = "Nominate"
		for i, p := range s.Players {
			if canNominate(*s, i) {
				t.Options = append(t.Options, p.Username)
			}
		}
	case models.Legislation1, models.Legislation2:
		t.Seat = s.PeekerIndex
		t.Task = "Discard"
		for _, c := range s.PeekedCards {
			if !slices.Contains(t.Options, string(c)) {
				t.Options = append(t.Options, string(c))
			}
		}
	case models.Executive:
		if *s.PendingAction == models.ActionExecution {
			t.Task = "Execute"
			for i, p := range s.Players {
				if !p.IsExecuted && i != t.Seat {
					t.Options = append(t.Options, p.Username)
				}
			}
		} else {
			t.Task = "Peek"
			t.Options = []string{"acknowledge"}
		}
	}
	return t
}
func (m *Match) View() MatchView {
	s := &m.g.state
	viewer := models.Player{Role: models.RoleHidden}
	if m.human {
		viewer = s.Players[0]
	}
	v := s.ObfuscateGameState(viewer)
	for i := range v.Players {
		v.Players[i].ID = ""
	}
	for i := range v.ChatHistory {
		v.ChatHistory[i].SenderID = ""
	}
	t := m.next()
	if !m.human || t.Seat != 0 {
		t.Options = nil
	} else if t.Task == "Peek" || t.Task == "Discard" {
		t.Cards = v.PeekedCards
	}
	var report []RoundRecord
	var trace []Trace
	var questions []Question
	president, nominee := m.officers()
	if s.Phase == models.GameOver {
		report = m.audit
		trace = m.trace
		questions = m.questions
	}
	return MatchView{DeckCount: len(s.Deck), DiscardCount: len(s.Discard), Report: report, Players: v.Players, Models: m.Models, Human: m.human, Round: m.round, Calls: m.Calls, Limit: m.Limit, Revision: m.Revision, Board: v.Board, President: president, Nominee: nominee, Trace: trace, Questions: questions, Phase: v.Phase, Winner: v.Winner, History: v.ChatHistory, Turn: t}
}

type Decision struct {
	Choice, Line, Remember string
	Ask                    string
	Answers                []int
	Beliefs                map[string]string
	Declaration            string
	InfluencedBy           string `json:"influenced_by"`
}

func (m *Match) Apply(d Decision) error {
	t := m.next()
	if !slices.Contains(t.Options, d.Choice) {
		return errors.New("Choice outside legal_choices. Retry this turn.")
	}
	if utf8.RuneCountInString(d.Line) > 1000 {
		return errors.New("Dialogue exceeds 1000 characters. Retry this turn.")
	}
	if utf8.RuneCountInString(d.Remember) > 500 {
		return errors.New("Reminder exceeds 500 characters. Retry this turn.")
	}
	g := m.g
	s := &g.state
	i := t.Seat
	p := s.Players[i]
	if t.Task == "Discuss" && d.Choice == "speak" && strings.TrimSpace(d.Line) == "" {
		return errors.New("Missing dialogue. Retry this turn.")
	}
	if t.Task == "Discuss" {
		if d.Choice == "speak" {
			d.Line = m.declare(t, d)
		}
		m.speakers = m.speakers[1:]
		m.conversation(t, d)
	} else {
		a := messages.ActionMessage{}
		a.SenderID = p.ID
		switch t.Task {
		case "Nominate", "Execute":
			a.Action = models.ActionNominate
			if t.Task == "Execute" {
				a.Action = models.ActionExecution
			}
			for j, target := range s.Players {
				if target.Username == d.Choice {
					a.TargetIndex = j
				}
			}
		case "Vote":
			yes := d.Choice == "yes"
			a.Action = models.ActionVote
			a.Vote = &yes
		case "Discard":
			a.Action = models.ActionLegislate
			a.TargetIndex = slices.Index(s.PeekedCards, models.Card(d.Choice))
		case "Peek":
			a.Action = models.ActionEndTurn
		}
		before := *s
		before.PeekedCards = slices.Clone(s.PeekedCards)
		if r := g.ProcessActionMessage(a); r.GetType() == messages.MessageTypeActionError {
			return errors.New("Rule check failed")
		}
		m.recordMove(t, d, before, a.TargetIndex)
		// A surviving government elected in the danger zone publicly rules
		// out Hitler for its chancellor, without confirming their party.
		if t.Task == "Vote" && s.Phase == models.Legislation1 && before.Board.FascistPolicies >= before.Board.DangerZoneStart {
			m.ruledOut[s.ChancellorIndex] = true
		}
		if t.Task == "Discard" || t.Task == "Peek" {
			m.notes[i] = append(m.notes[i], fmt.Sprintf("Round %d: saw %v, %s %s", m.round, before.PeekedCards, t.Task, d.Choice))
		}
		if t.Task == "Nominate" {
			g.announce(fmt.Sprintf("Round %d · %s nominated %s", m.round, p.Username, d.Choice))
			// A challenger opens. The nominee can answer before anyone votes.
			for j := 1; j < len(s.Players); j++ {
				k := (i + j) % len(s.Players)
				if k != a.TargetIndex && !s.Players[k].IsExecuted {
					m.speakers = append(m.speakers, k)
					break
				}
			}
			if m.human && !s.Players[0].IsExecuted && i != 0 && a.TargetIndex != 0 && !slices.Contains(m.speakers, 0) {
				m.speakers = append(m.speakers, 0)
			}
			m.openFloor(append(m.speakers, a.TargetIndex, i)...)
			m.conversation(t, d)
		}
		if t.Task == "Vote" && s.Phase != models.Election {
			var yes, no []string
			for j, v := range before.Votes {
				if v == models.VoteJa {
					yes = append(yes, s.Players[j].Username)
				} else if v == models.VoteNein {
					no = append(no, s.Players[j].Username)
				}
			}
			g.announce(fmt.Sprintf("%d–%d · Yes: %s · No: %s", len(yes), len(no), strings.Join(yes, ", "), strings.Join(no, ", ")))
		}
		if t.Task == "Execute" {
			g.announce(p.Username + " executed " + d.Choice)
		}
		if s.Board.FascistPolicies != before.Board.FascistPolicies || s.Board.LiberalPolicies != before.Board.LiberalPolicies {
			color := "Blue"
			if s.Board.FascistPolicies > before.Board.FascistPolicies {
				color = "Red"
			}
			g.announce(color + " policy enacted")
			if before.Phase == models.Legislation2 && s.Phase != models.GameOver {
				m.openFloor(i, before.PresidentIndex)
			}
		}
	}
	if (t.Task == "Discuss" && d.Choice == "speak" || t.Task == "Nominate" || t.Task == "Execute") && strings.TrimSpace(d.Line) != "" {
		g.appendChat("", p.Username, d.Line)
		r := &m.audit[len(m.audit)-1]
		r.Lines = append(r.Lines, Statement{Seat: i, Text: d.Line})
	}
	if d.Remember != "" {
		m.notes[i] = append(m.notes[i], d.Remember)
	}
	if m.beliefs[i] == nil {
		m.beliefs[i] = map[string]string{}
	}
	for j, player := range s.Players {
		if label := d.Beliefs[player.Username]; j != i && (label == "trusted" || label == "uncertain" || label == "suspect" || label == "possible_hitler") {
			m.beliefs[i][player.Username] = label
		}
	}
	m.reconcileBeliefs()
	if s.Phase == models.Nomination && len(m.speakers) == 0 {
		m.round++
	}
	m.Revision++
	return nil
}
