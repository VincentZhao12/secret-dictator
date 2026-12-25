package game

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/VincentZhao12/secret-hitler/backend/internal/messages"
	"github.com/VincentZhao12/secret-hitler/backend/internal/models"
)

func NewSoloGame(m *Manager) (*Game, string, error) {
	g := NewGame(m)
	g.solo = true
	names := drawNames()
	names[0] = "You"
	for i, name := range names {
		id := generateRandomID(32)
		if _, err := g.state.AddPlayer(id, name); err != nil {
			return nil, "", err
		}
		if i == 0 {
			g.SetHostID(id)
		} else {
			g.state.Players[i].IsBot = true
			g.state.Players[i].IsConnected = true
		}
	}
	if err := g.state.StartGame(); err != nil {
		return nil, "", err
	}
	return g, g.HostID, nil
}

// The previous president becomes eligible at a small table. Otherwise
// a three-player endgame can leave the president with no legal nominee.
func canNominate(s models.GameState, i int) bool {
	if i == s.PresidentIndex || i == s.PrevChancellorIndex || s.Players[i].IsExecuted {
		return false
	}
	alive := 0
	for _, p := range s.Players {
		if !p.IsExecuted {
			alive++
		}
	}
	return alive <= 5 || i != s.PrevPresidentIndex
}

// Return a seat only when the rules require a choice. Humans can vote
// before, between or after the bots, without being played by the server.
func nextBot(s models.GameState) int {
	var i int
	switch s.Phase {
	case models.Nomination, models.Executive, models.Legislation1:
		i = s.PresidentIndex
	case models.Legislation2:
		i = s.ChancellorIndex
	case models.Election:
		for j, p := range s.Players {
			if p.IsBot && !p.IsExecuted && s.Votes[j] == models.VotePending {
				return j
			}
		}
		return -1
	default:
		return -1
	}
	if s.Players[i].IsBot {
		return i
	}
	return -1
}

// Called with the room lock held. Re-read the state when the timer fires:
// the human may have voted, refreshed, or left since the last broadcast.
func (g *Game) scheduleBot() {
	if !g.solo || g.botPending || nextBot(g.state) < 0 {
		return
	}
	delay := 1500 * time.Millisecond
	if g.state.Phase == models.Election {
		delay = 450 * time.Millisecond
	}
	g.botPending = true
	time.AfterFunc(delay, func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.botPending = false
		i := nextBot(g.state)
		if i < 0 {
			return
		}
		view := g.state.ObfuscateGameState(g.state.Players[i])
		action := localChoice(view, i, g.suspicion)
		g.ProcessActionMessage(action)
		g.scheduleBot()
	})
}

// Decide from exactly the information this seat could see in the browser.
// Suspicion is a public tally of policy outcomes, shared by all seats.
func localChoice(s models.GameState, i int, suspicion [5]int) messages.ActionMessage {
	p := s.Players[i]
	var a messages.ActionMessage
	a.SenderID = p.ID
	switch s.Phase {
	case models.Election:
		// Usually support your own ticket. At two failures avoid a blind draw.
		risk := suspicion[s.NomineeIndex] + suspicion[s.PresidentIndex]
		yes := i == s.NomineeIndex || i == s.PresidentIndex || s.Board.ElectionTracker.FailedElections == 2 ||
			s.Players[s.NomineeIndex].Role == models.RoleHitler || rand.Intn(100) < max(15, 70-risk*15)
		a.Action = models.ActionVote
		a.Vote = &yes
	case models.Legislation1, models.Legislation2:
		a.Action = models.ActionLegislate
		discard := models.CardFascist
		if p.Role != models.RoleLiberal {
			discard = models.CardLiberal
		}
		for j, card := range s.PeekedCards {
			if card == discard {
				a.TargetIndex = j
				break
			}
		}
	case models.Nomination, models.Executive:
		if s.Phase == models.Executive && *s.PendingAction == models.ActionPolicyPeek {
			a.Action = models.ActionEndTurn
			break
		}
		a.Action = models.ActionNominate
		if s.Phase == models.Executive {
			a.Action = models.ActionExecution
		}
		best := -10000
		for j, target := range s.Players {
			if j == i || target.IsExecuted {
				continue
			}
			score := rand.Intn(5)
			if a.Action == models.ActionNominate {
				if !canNominate(s, j) {
					continue
				}
				score -= suspicion[j] * 2
				if target.Role == models.RoleHitler && s.Board.FascistPolicies >= s.Board.DangerZoneStart {
					score += 100
				}
			} else {
				if target.Role == models.RoleHitler {
					continue
				}
				score += suspicion[j] * 2
			}
			if score > best {
				best = score
				a.TargetIndex = j
			}
		}
	}
	return a
}

func (g *Game) announce(text string) {
	g.appendChat("", "Table", text)
}

func (g *Game) appendChat(id, name, text string) {
	g.state.ChatHistory = append(g.state.ChatHistory, models.ChatEntry{SenderID: id, SenderName: name, Text: text, SentAtUnix: time.Now().Unix()})
	if len(g.state.ChatHistory) > maxChatHistory {
		g.state.ChatHistory = g.state.ChatHistory[1:]
	}
}

func (g *Game) recordVote(yes, total int) {
	s := &g.state
	var against []string
	for i, v := range s.Votes {
		if v == models.VoteNein {
			against = append(against, s.Players[i].Username)
		}
	}
	text := fmt.Sprintf("%s + %s · %d–%d", s.Players[s.PresidentIndex].Username, s.Players[s.NomineeIndex].Username, yes, total-yes)
	if len(against) > 0 {
		text += " · Nein: " + strings.Join(against, ", ")
	}
	g.announce(text)
}

func (g *Game) recordPolicy(card, discarded models.Card) {
	delta := -1
	if card == models.CardFascist {
		delta = 1
	}
	for _, i := range []int{g.state.PresidentIndex, g.state.ChancellorIndex} {
		g.suspicion[i] += delta
	}
	president := g.state.Players[g.state.PresidentIndex]
	chancellor := g.state.Players[g.state.ChancellorIndex]
	g.announce(fmt.Sprintf("%s + %s · %s policy", president.Username, chancellor.Username, card))
	if card != models.CardFascist {
		return
	}
	// Both officers saw the same two cards. A president can bluff about
	// passing blue, and a chancellor can deny throwing one away.
	if president.IsBot {
		claim := "Two reds left after my discard."
		if discarded == models.CardLiberal || (president.Role != models.RoleLiberal && rand.Intn(2) == 0) {
			claim = "I passed a blue and a red."
		}
		g.appendChat(president.ID, president.Username, claim)
	}
	if chancellor.IsBot {
		line := "Both red. I had no choice."
		if rand.Intn(2) == 0 {
			line = "No blue made it to me."
		}
		g.appendChat(chancellor.ID, chancellor.Username, line)
	}
}
