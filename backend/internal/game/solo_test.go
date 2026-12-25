package game

import (
	"testing"

	"github.com/VincentZhao12/secret-hitler/backend/internal/messages"
	"github.com/VincentZhao12/secret-hitler/backend/internal/models"
)

func newTable(t *testing.T) *Game {
	t.Helper()
	g, id, err := NewSoloGame(NewManager())
	if err != nil {
		t.Fatal(err)
	}
	if len(g.state.Players) != 5 || g.state.Players[0].ID != id {
		t.Fatal("expected human in first seat")
	}
	for i, p := range g.state.Players {
		if p.IsBot != (i != 0) {
			t.Fatalf("bad controller at seat %d", i)
		}
	}
	return g
}

func TestSoloGamesFinish(t *testing.T) {
	// Advance the same choices as the timer without sleeping. Seat zero is
	// driven by the test only when the scheduler yields to the human.
	wins := map[models.Team]int{}
	for n := 0; n < 1000; n++ {
		g := newTable(t)
		for step := 0; step < 300 && g.state.Phase != models.GameOver; step++ {
			i := nextBot(g.state)
			if i < 0 {
				i = 0
			}
			player := g.state.Players[i]
			if player.IsExecuted {
				t.Fatalf("waiting for dead player in %s", g.state.Phase)
			}
			view := g.state.ObfuscateGameState(player)
			a := localChoice(view, i, g.suspicion)
			if i == 0 && a.Action == models.ActionVote {
				*a.Vote = n%2 == 0
			}
			if reply := g.ProcessActionMessage(a); reply.GetType() == messages.MessageTypeActionError {
				t.Fatalf("game %d step %d: %s rejected for %d in %s: %v", n, step, a.Action, i, g.state.Phase, reply)
			}
		}
		if g.state.Phase != models.GameOver || nextBot(g.state) != -1 || g.state.Winner == models.TeamUnassigned {
			t.Fatalf("game %d stuck in %s", n, g.state.Phase)
		}
		wins[g.state.Winner]++
	}
	t.Log(wins)
}

func TestSoloPrivacyAndBallots(t *testing.T) {
	g := newTable(t)
	if _, err := g.NewPlayer("Late"); err == nil {
		t.Fatal("joined after deal")
	}
	s := &g.state
	s.PresidentIndex = 0
	g.ProcessActionMessage(localChoice(s.ObfuscateGameState(s.Players[0]), 0, g.suspicion))
	vote := localChoice(s.ObfuscateGameState(s.Players[1]), 1, g.suspicion)
	g.ProcessActionMessage(vote)
	if g.ProcessActionMessage(vote).GetType() != messages.MessageTypeActionError {
		t.Fatal("duplicate vote")
	}
	s.Discard = []models.Card{models.CardLiberal}
	for _, phase := range []models.GamePhase{models.Election, models.Paused} {
		s.Phase = phase
		if phase == models.Paused {
			s.ResumePhase = models.Election
		}
		view := s.ObfuscateGameState(s.Players[0])
		if view.Votes[1] != models.VoteHidden || view.Players[1].ID != "" || view.PlayerIndexMap != nil {
			t.Fatal("leaked vote or seat credentials")
		}
		for _, pile := range [][]models.Card{view.Deck, view.Discard} {
			for _, c := range pile {
				if c != models.CardHidden {
					t.Fatal("leaked card")
				}
			}
		}
	}
}

func TestSoloLastThree(t *testing.T) {
	g := newTable(t)
	s := &g.state
	s.Players[0].IsExecuted = true
	s.Players[1].IsExecuted = true
	s.PresidentIndex = 2
	s.PrevPresidentIndex = 3
	s.PrevChancellorIndex = 4
	a := localChoice(s.ObfuscateGameState(s.Players[2]), 2, g.suspicion)
	if a.TargetIndex != 3 {
		t.Fatal("only eligible candidate is former president")
	}
	g.ProcessActionMessage(a)
	for i := 2; i < 5; i++ {
		if nextBot(*s) != i {
			t.Fatal("wrong voter")
		}
		v := localChoice(s.ObfuscateGameState(s.Players[i]), i, g.suspicion)
		*v.Vote = true
		g.ProcessActionMessage(v)
	}
	if s.Phase != models.Legislation1 || len(s.ObfuscateGameState(s.Players[2]).PeekedCards) != 3 || len(s.ObfuscateGameState(s.Players[3]).PeekedCards) != 0 {
		t.Fatal("incorrect private draw")
	}
}

func TestSoloExecutiveActions(t *testing.T) {
	g := newTable(t)
	s := &g.state
	s.PresidentIndex = 1
	s.Phase = models.Executive
	power := models.ActionExecution
	s.PendingAction = &power
	for _, a := range []messages.ActionMessage{
		*messages.NewActionMessage(s.Players[0].ID, models.ActionEndTurn, 0, false, ""),
		*messages.NewActionMessage(s.Players[1].ID, models.ActionExecution, 1, false, ""),
		*messages.NewActionMessage(s.Players[1].ID, models.ActionPolicyPeek, 0, false, ""),
	} {
		if g.ProcessActionMessage(a).GetType() != messages.MessageTypeActionError {
			t.Fatalf("allowed illegal action: %s", a.Action)
		}
	}
	s.Players[0].Role = models.RoleLiberal
	s.Players[1].Role = models.RoleHitler
	g.ProcessActionMessage(*messages.NewActionMessage(s.Players[1].ID, models.ActionExecution, 0, false, ""))
	if !s.Players[0].IsExecuted || nextBot(*s) != 2 {
		t.Fatal("game should continue with human spectating")
	}
}

func TestSoloDecidingElection(t *testing.T) {
	g := newTable(t)
	s := &g.state
	s.PresidentIndex = 0
	s.Players[1].Role = models.RoleHitler
	s.Board.FascistPolicies = s.Board.DangerZoneStart
	g.ProcessActionMessage(*messages.NewActionMessage(s.Players[0].ID, models.ActionNominate, 1, false, ""))
	for _, p := range s.Players {
		g.ProcessActionMessage(*messages.NewActionMessage(p.ID, models.ActionVote, 0, true, ""))
	}
	if s.Phase != models.GameOver || s.Winner != models.TeamFascist || len(s.Deck) != 17 {
		t.Fatal("decisive election must end before drawing")
	}
	for _, p := range s.ObfuscateGameState(s.Players[0]).Players {
		if p.Role == models.RoleHidden {
			t.Fatal("missing team reveal")
		}
	}
}
