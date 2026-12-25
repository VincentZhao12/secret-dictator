package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/VincentZhao12/secret-hitler/backend/internal/game"
	"github.com/VincentZhao12/secret-hitler/backend/internal/messages"
	"github.com/VincentZhao12/secret-hitler/backend/internal/models"
	"github.com/gorilla/websocket"
)

func TestSoloConnectAndResume(t *testing.T) {
	m := game.NewManager()
	w := httptest.NewRecorder()
	SoloGame(m)(w, httptest.NewRequest(http.MethodPost, "/games/solo", nil))
	var room JoinGameResponse
	if w.Code != http.StatusCreated || json.Unmarshal(w.Body.Bytes(), &room) != nil {
		t.Fatal(w.Body.String())
	}
	srv := httptest.NewServer(Play(m))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "?game=" + room.GameID + "&player=" + room.PlayerID
	connect := func() (*websocket.Conn, models.GameState) {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial(url, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		c.SetReadDeadline(time.Now().Add(6 * time.Second))
		var msg messages.GameStateMessage
		if err := c.ReadJSON(&msg); err != nil {
			t.Fatal(err)
		}
		return c, msg.GameState
	}
	c, s := connect()
	if s.Phase != models.Nomination || len(s.Players) != 5 {
		t.Fatal("missing deal")
	}
	if s.PresidentIndex == 0 {
		if err := c.WriteJSON(messages.NewActionMessage("ignored", models.ActionNominate, 1, false, "")); err != nil {
			t.Fatal(err)
		}
	}
	var ballot messages.GameStateMessage
	if err := c.ReadJSON(&ballot); err != nil {
		t.Fatal(err)
	}
	if ballot.GameState.Phase != models.Election {
		t.Fatal("expected election")
	}
	c.Close()
	_, s = connect()
	if s.Phase != models.Election || s.NomineeIndex != ballot.GameState.NomineeIndex || s.Votes[0] != models.VotePending {
		t.Fatal("ballot lost on refresh")
	}
}
