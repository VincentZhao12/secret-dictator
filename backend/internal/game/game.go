package game

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"github.com/VincentZhao12/secret-hitler/backend/internal/messages"
	"github.com/VincentZhao12/secret-hitler/backend/internal/models"
	"github.com/VincentZhao12/secret-hitler/backend/internal/repository"
	"github.com/gorilla/websocket"
)

type Game struct {
	state       models.GameState
	ID          string
	HostID      string
	solo        bool
	botPending  bool
	suspicion   [5]int
	Connections map[string]*websocket.Conn
	manager     *Manager
	mu          sync.Mutex
}

const maxChatLength = 500
const maxChatHistory = 200

func generateRandomID(length int) string {
	b := make([]byte, length/2)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func NewGame(manager *Manager) *Game {
	g := &Game{
		ID:          generateRandomID(8),
		state:       models.NewGameState(),
		manager:     manager,
		Connections: make(map[string]*websocket.Conn),
	}

	return g
}

func (g *Game) SetHostID(id string) {
	g.HostID = id
	g.state.HostID = id
}

func (g *Game) AddConnection(id string, conn *websocket.Conn) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	player := g.state.GetPlayerByID(id)
	if player == nil || player.IsBot {
		return repository.ErrPlayerNotFound
	}
	if old := g.Connections[id]; old != nil {
		old.Close()
	}
	player.IsConnected = true
	g.Connections[id] = conn
	if g.state.Phase == models.Paused {
		ready := true
		for _, p := range g.state.Players {
			if !p.IsBot && !p.IsConnected {
				ready = false
			}
		}
		if ready {
			g.state.Phase = g.state.ResumePhase
			g.state.ResumePhase = ""
		}
	}
	g.broadcastGameState()
	g.scheduleBot()
	return nil
}

func (g *Game) CanBeDeleted() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.Connections) == 0 && (g.solo || g.state.Phase == models.GameOver || g.state.Phase == models.Setup)
}

func (g *Game) DropConnection(id string, conn *websocket.Conn) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Connections[id] != conn {
		return
	}
	delete(g.Connections, id)
	g.state.GetPlayerByID(id).IsConnected = false
	switch g.state.Phase {
	case models.Setup:
		g.state.RemovePlayer(id)
		if g.HostID == id {
			g.SetHostID("")
			if len(g.state.Players) > 0 {
				g.SetHostID(g.state.Players[0].ID)
			}
		}
	case models.GameOver, models.Paused:
	default:
		g.state.ResumePhase = g.state.Phase
		g.state.Phase = models.Paused
	}
	g.broadcastGameState()
}

func (g *Game) NewPlayer(username string) (*models.Player, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	playerID := generateRandomID(32)
	player, err := g.state.AddPlayer(playerID, username)
	if err != nil {
		return nil, err
	}

	// Set host to first player if not already set
	if g.HostID == "" {
		g.SetHostID(playerID)
	}

	g.broadcastGameState()

	return player, nil
}

func (g *Game) broadcastGameState() {
	for id, conn := range g.Connections {
		view := g.state.ObfuscateGameState(*g.state.GetPlayerByID(id))
		writeMessage(conn, messages.NewGameStateMessage("server", view))
	}
}

func writeMessage(conn *websocket.Conn, msg messages.Message) {
	conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	if err := conn.WriteJSON(msg); err != nil {
		conn.Close()
	}
}

func (g *Game) validateActionMessage(message messages.ActionMessage, requiresPresident bool, requiresTarget bool) *messages.ActionErrorMessage {
	president := g.state.GetPlayer(g.state.PresidentIndex)
	if requiresPresident && (president == nil || president.ID != message.SenderID) {
		return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
	}

	if requiresTarget && (message.TargetIndex < 0 || message.TargetIndex >= len(g.state.Players)) {
		return messages.NewActionErrorMessage(message.SenderID, messages.InvalidTarget)
	}

	targetPlayer := g.state.GetPlayer(message.TargetIndex)
	if requiresTarget && (targetPlayer == nil || targetPlayer.IsExecuted) {
		return messages.NewActionErrorMessage(message.SenderID, messages.InvalidTarget)
	}

	sender := g.state.GetPlayerByID(message.SenderID)
	if sender != nil && sender.IsExecuted {
		return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
	}

	return nil
}

func (g *Game) NewTurn() {
	g.state.NewTurn()
	g.broadcastGameState()
}

func (g *Game) PlaceCard(card models.Card) bool {
	return g.state.PlaceCard(card)
}

// All human and timer actions share the room lock and the same validation.
func (g *Game) HandleAction(id string, conn *websocket.Conn, message messages.ActionMessage) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Connections[id] != conn {
		return
	}
	message.SenderID = id
	reply := g.ProcessActionMessage(message)
	if reply.GetType() == messages.MessageTypeActionError || message.Action == models.ActionInvestigate || message.Action == models.ActionPolicyPeek {
		writeMessage(conn, reply)
	}
	g.scheduleBot()
}

func (g *Game) ProcessActionMessage(message messages.ActionMessage) messages.Message {
	p := g.state.GetPlayerByID(message.SenderID)
	if p == nil {
		return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
	}
	if p.IsExecuted {
		return messages.NewActionErrorMessage(p.ID, messages.NotAllowed)
	}
	if g.state.Phase == models.Executive && message.Action != models.ActionChatSend {
		pending := g.state.PendingAction
		if pending == nil {
			return messages.NewActionErrorMessage(p.ID, messages.NotAllowed)
		}
		acknowledge := message.Action == models.ActionEndTurn && (*pending == models.ActionPolicyPeek || *pending == models.ActionInvestigate)
		if !acknowledge && message.Action != *pending {
			return messages.NewActionErrorMessage(p.ID, messages.NotAllowed)
		}
	}
	switch message.Action {
	case models.ActionChatSend:
		trimmedText := strings.TrimSpace(message.Text)
		if trimmedText == "" || len(trimmedText) > maxChatLength {
			return messages.NewActionErrorMessage(message.SenderID, messages.InvalidAction(message.Action))
		}

		g.appendChat(p.ID, p.Username, trimmedText)
		g.broadcastGameState()

		return messages.NewGameStateMessage(
			"server",
			g.state.ObfuscateGameState(*p),
		)

	case models.ActionStartGame:
		// Only host can start the game
		if message.SenderID != g.HostID {
			return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
		}

		err := g.state.StartGame()
		if err != nil {
			return messages.NewActionErrorMessage(message.SenderID, messages.CouldNotStart)
		}

		g.broadcastGameState()

		return messages.NewGameStateMessage(
			"server",
			g.state.ObfuscateGameState(*p),
		)

	case models.ActionInvestigate:
		if errorMessage := g.validateActionMessage(message, true, true); errorMessage != nil {
			return errorMessage
		}

		if g.state.Phase != models.Executive {
			return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
		}

		forPlayer := g.state.GetPlayer(g.state.PresidentIndex)
		player := g.state.GetPlayer(message.TargetIndex)

		if forPlayer == nil || player == nil {
			return messages.NewActionErrorMessage(message.SenderID, messages.InvalidAction(message.Action))
		}

		return messages.NewGameStateMessage(
			"server",
			g.state.RevealPlayer(*forPlayer, *player),
		)

	case models.ActionSpecialElection:
		if errorMessage := g.validateActionMessage(message, true, true); errorMessage != nil {
			return errorMessage
		}

		if g.state.Phase != models.Executive {
			return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
		}

		g.state.ResumeOrderIndex = (g.state.PresidentIndex + 1) % len(g.state.Players)

		newPresidentIndex := message.TargetIndex
		g.state.PresidentIndex = newPresidentIndex
		g.state.Phase = models.Nomination
		g.state.ChancellorIndex = -1
		g.state.NomineeIndex = -1
		g.state.Votes = nil
		g.state.PendingAction = nil
		g.state.PeekedCards = nil
		g.state.PeekerIndex = -1

		g.broadcastGameState()

		return messages.NewGameStateMessage(
			"server",
			g.state.ObfuscateGameState(*p),
		)

	case models.ActionPolicyPeek:
		if errorMessage := g.validateActionMessage(message, true, false); errorMessage != nil {
			return errorMessage
		}

		if g.state.Phase != models.Executive {
			return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
		}
		g.state.PeekedCards = []models.Card{g.state.Deck[0]}
		g.state.PeekerIndex = g.state.PresidentIndex

		return messages.NewGameStateMessage(
			"server",
			g.state.ObfuscateGameState(*p),
		)

	case models.ActionExecution:
		if errorMessage := g.validateActionMessage(message, true, true); errorMessage != nil {
			return errorMessage
		}

		if g.state.Phase != models.Executive {
			return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
		}

		targetPlayer := g.state.GetPlayer(message.TargetIndex)
		if targetPlayer == p {
			return messages.NewActionErrorMessage(p.ID, messages.InvalidTarget)
		}
		if targetPlayer != nil {
			targetPlayer.IsExecuted = true
			if g.solo {
				g.announce(p.Username + " → " + targetPlayer.Username + " · Execution")
			}
		}

		if g.state.EndGameIfNecessary() {
			g.broadcastGameState()
		} else {
			g.NewTurn()
		}

		return messages.NewGameStateMessage(
			"server",
			g.state.ObfuscateGameState(*p),
		)

	case models.ActionVote:
		if errorMessage := g.validateActionMessage(message, false, false); errorMessage != nil {
			return errorMessage
		}

		if g.state.Phase != models.Election {
			return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
		}

		if message.Vote == nil || g.state.Votes[g.state.PlayerIndexMap[p.ID]] != models.VotePending {
			return messages.NewActionErrorMessage(message.SenderID, messages.InvalidAction(message.Action))
		}

		if *message.Vote {
			g.state.Votes[g.state.PlayerIndexMap[message.SenderID]] = models.VoteJa
		} else {
			g.state.Votes[g.state.PlayerIndexMap[message.SenderID]] = models.VoteNein
		}

		eligibleVoters := 0
		votes := 0
		yesVotes := 0
		for i, vote := range g.state.Votes {
			if g.state.Players[i].IsExecuted {
				continue
			}
			eligibleVoters++
			if vote != models.VotePending {
				votes++
			}
			if vote == models.VoteJa {
				yesVotes++
			}
		}

		if votes == eligibleVoters {
			if g.solo {
				g.recordVote(yesVotes, eligibleVoters)
			}
			if yesVotes > eligibleVoters/2 {
				g.state.Board.ElectionTracker.FailedElections = 0
				g.state.ChancellorIndex = g.state.NomineeIndex
				g.state.Phase = models.Legislation1
				g.state.PeekerIndex = g.state.PresidentIndex

				if g.state.Players[g.state.ChancellorIndex].Role == models.RoleHitler && g.state.Board.FascistPolicies >= g.state.Board.DangerZoneStart {
					g.state.EndGame(models.TeamFascist)
					g.broadcastGameState()
					return messages.NewGameStateMessage(
						"server",
						g.state.ObfuscateGameState(*p),
					)
				}
				// Draw 3 cards
				if len(g.state.Deck) < 3 {
					g.state.ShuffleDeck()
				}
				g.state.PeekedCards = g.state.Deck[:3]
				g.state.Deck = g.state.Deck[3:]

			} else {
				g.state.Board.ElectionTracker.FailedElections++

				if g.state.Board.ElectionTracker.FailedElections == g.state.Board.ElectionTracker.MaxFailures {
					g.state.Board.ElectionTracker.FailedElections = 0
					// Draw top policy
					if len(g.state.Deck) < 1 {
						g.state.ShuffleDeck()
					}
					topCard := g.state.Deck[0]
					g.state.Deck = g.state.Deck[1:]

					if g.solo {
						g.announce("Three failed elections. Top policy: " + string(topCard) + ".")
					}
					if g.PlaceCard(topCard) {
						g.broadcastGameState()
						return messages.NewGameStateMessage(
							"server",
							g.state.ObfuscateGameState(*p),
						)
					}
				} else {
					g.NewTurn()
				}
			}
		}

		g.broadcastGameState()

		return messages.NewGameStateMessage(
			"server",
			g.state.ObfuscateGameState(*p),
		)

	case models.ActionNominate:
		if errorMessage := g.validateActionMessage(message, true, true); errorMessage != nil {
			return errorMessage
		}

		if g.state.Phase != models.Nomination {
			return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
		}

		if !canNominate(g.state, message.TargetIndex) {
			return messages.NewActionErrorMessage(message.SenderID, messages.InvalidTarget)
		}

		g.state.NomineeIndex = message.TargetIndex
		g.state.Phase = models.Election
		g.state.Votes = make([]models.VoteResult, len(g.state.Players))

		g.broadcastGameState()

		return messages.NewGameStateMessage(
			"server",
			g.state.ObfuscateGameState(*p),
		)

	case models.ActionLegislate:
		if errorMessage := g.validateActionMessage(message, false, false); errorMessage != nil {
			return errorMessage
		}

		peeker := g.state.GetPlayer(g.state.PeekerIndex)
		if peeker == nil || message.SenderID != peeker.ID {
			return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
		}

		if (g.state.Phase != models.Legislation1 && g.state.Phase != models.Legislation2) || message.TargetIndex < 0 || message.TargetIndex >= len(g.state.PeekedCards) {
			return messages.NewActionErrorMessage(message.SenderID, messages.InvalidAction(message.Action))
		}

		switch g.state.Phase {
		case models.Legislation1:
			g.state.Discard = append(g.state.Discard, g.state.PeekedCards[message.TargetIndex])
			g.state.PeekedCards = append(g.state.PeekedCards[:message.TargetIndex], g.state.PeekedCards[message.TargetIndex+1:]...)
			g.state.Phase = models.Legislation2
			g.state.PeekerIndex = g.state.ChancellorIndex
		case models.Legislation2:
			removedCard := g.state.PeekedCards[message.TargetIndex]
			remainingCard := g.state.PeekedCards[(message.TargetIndex+1)%2]
			g.state.Discard = append(g.state.Discard, removedCard)
			g.state.PeekedCards = nil
			g.state.PeekerIndex = -1

			if g.solo {
				g.recordPolicy(remainingCard, removedCard)
			}
			g.PlaceCard(remainingCard)
		}

		g.broadcastGameState()

		return messages.NewGameStateMessage(
			"server",
			g.state.ObfuscateGameState(*p),
		)

	case models.ActionProposeVeto:

	case models.ActionApproveVeto:

	case models.ActionRejectVeto:

	case models.ActionEndTurn:
		if errorMessage := g.validateActionMessage(message, true, false); errorMessage != nil {
			return errorMessage
		}

		if g.state.Phase != models.Executive {
			return messages.NewActionErrorMessage(message.SenderID, messages.NotAllowed)
		}

		g.NewTurn()

		return messages.NewGameStateMessage(
			"server",
			g.state.ObfuscateGameState(*p),
		)
	}

	return messages.NewActionErrorMessage(message.SenderID, messages.InvalidAction(message.Action))
}
