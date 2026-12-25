package game

import (
	"strings"
	"testing"

	"github.com/VincentZhao12/secret-hitler/backend/internal/models"
)

func TestMixedMatch(t *testing.T) {
	for n := 0; n < 60; n++ {
		m, err := NewMatch([5]string{"", "Kit", "Mara", "Eli", "Jo"}, 200)
		if err != nil {
			t.Fatal(err)
		}
		for step := 0; step < 450; step++ {
			v := m.View()
			if v.Phase == models.GameOver {
				break
			}
			turn := m.next()
			if v.Turn.Seat == 0 {
				if len(v.Turn.Options) == 0 {
					t.Fatal("human missing choices")
				}
				if turn.Task == "Discard" && len(v.Turn.Cards) < 2 {
					t.Fatal("human missing hand")
				}
			} else if v.Turn.Options != nil || v.Turn.Cards != nil {
				t.Fatal("model options or cards visible")
			}
			d := Decision{Choice: turn.Options[0], Line: "Tell me what you saw"}
			if turn.Task == "Vote" && n%3 == 0 {
				d.Choice = "no"
			}
			if err := m.Apply(d); err != nil {
				t.Fatal(err)
			}
		}
		if m.View().Phase != models.GameOver {
			t.Fatal("stuck")
		}
	}
}
func TestIsolatedObservation(t *testing.T) {
	m, _ := NewMatch([5]string{"a", "b", "c", "d", "e"}, 30)
	s := &m.g.state
	s.Players[0].Role = models.RoleLiberal
	s.PresidentIndex = 0
	m.notes[1] = []string{"PRIVATE_ONE"}
	m.notes[0] = []string{"PRIVATE_ZERO"}
	prompt := m.Prompt()
	if !strings.Contains(prompt, "PRIVATE_ZERO") || strings.Contains(prompt, "PRIVATE_ONE") || strings.Contains(prompt, "(hitler)") || strings.Contains(prompt, s.HostID) {
		t.Fatal("wrong prompt audience")
	}
	if err := m.Apply(Decision{Choice: s.Players[1].Username, Line: "What do you think, Kit?"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.Prompt(), "PRIVATE_ZERO") || !strings.Contains(m.Prompt(), "What do you think, Kit?") {
		t.Fatal("private memory or public speech misrouted")
	}
}

func TestAdminFacts(t *testing.T) {
	m, _ := NewMatch([5]string{"a", "b", "c", "d", "e"}, 30)
	s := &m.g.state
	s.PresidentIndex = 0
	s.Deck[0], s.Deck[1], s.Deck[2] = models.CardLiberal, models.CardFascist, models.CardFascist
	move := func(choice, claim string) {
		t.Helper()
		if m.View().Report != nil {
			t.Fatal("audit exposed during play")
		}
		if err := m.Apply(Decision{Choice: choice, Declaration: claim, Line: "quote", Remember: "private"}); err != nil {
			t.Fatal(err)
		}
	}
	move(s.Players[1].Username, "")
	move("speak", "no")
	move("pass", "")
	move("pass", "")
	for i := 0; i < 5; i++ {
		move("yes", "")
	}
	move("liberal", "")
	move("fascist", "")
	move("speak", "2")
	move("speak", "3")
	if m.View().Report != nil {
		t.Fatal("private facts visible before reveal")
	}
	s.EndGame(models.TeamFascist)
	r := m.View().Report[0]
	if len(r.Deck) != 17 || len(r.Remaining) != 14 || len(r.Draw) != 3 || r.Draw[0] != models.CardLiberal || len(r.Passed) != 2 || r.Passed[0] != models.CardFascist || r.Discards[0] != models.CardLiberal || r.Discards[1] != models.CardFascist || r.Policy != models.CardFascist {
		t.Fatal("bad card trail", r)
	}
	if len(r.Claims) != 2 || r.Claims[0].Actual != 2 || r.Claims[1].Claimed != 3 || r.Claims[1].Actual != 2 || r.Pledges[2] != "no" || r.Votes[2] != "yes" {
		t.Fatal("bad comparison", r)
	}
}
func TestRoster(t *testing.T) {
	if len(Roster) != 23 {
		t.Fatal("missing names")
	}
	for _, p := range Roster {
		if p.Style == "" || p.Tactic == "" || persona(p.Name) != p {
			t.Fatal(p.Name)
		}
	}
	names := drawNames()
	m, err := NewCastMatch([5]string{"a", "b", "c", "d", "e"}, 30, names)
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range names {
		m.g.state.PresidentIndex = i
		if !strings.Contains(m.Prompt(), persona(n).Tactic) {
			t.Fatal("wrong persona")
		}
	}
	names[1] = names[0]
	if validNames(names) {
		t.Fatal("duplicate seats")
	}
}
