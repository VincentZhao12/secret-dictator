package arena

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/VincentZhao12/secret-hitler/backend/internal/game"
)

type Server struct {
	article         *recap
	generation      uint64
	mu              sync.Mutex
	session, access string
	pending         attempt
	reg             registration
	models          []Model
	match           *game.Match
	id              string
	busy            bool
	cancel          context.CancelFunc
	invoke          func(context.Context, string, string, string) (string, error)
}
type command struct {
	Archive                               *replay
	Action, ID, Choice, Line, Declaration string
	Names                                 [5]string
	Models                                [5]string
	Limit, Revision                       int
	FullGame                              bool
}
type status struct {
	Article    *recap `json:",omitempty"`
	Roster     []game.Persona
	Connected  bool
	Models     []Model
	ID         string
	Match      *game.MatchView
	Error, URL string
}

// Keep authorization codes out of the normal request logger. Only enable
// this handler on a local development listener.
func Local(next http.Handler) http.Handler {
	s := &Server{invoke: infer}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/callback" && r.URL.Path != "/api/arena" {
			next.ServeHTTP(w, r)
			return
		}
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !net.ParseIP(host).IsLoopback() || "http://"+r.Host != origin {
			http.Error(w, "Open the local game at "+origin, 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
		defer cancel()
		s.mu.Lock()
		defer s.mu.Unlock()
		cookie, _ := r.Cookie("arena-session")
		valid := cookie != nil && s.session != "" && cookie.Value == s.session
		if r.URL.Path == "/auth/callback" {
			if !valid || s.pending.state == "" || r.URL.Query().Get("state") != s.pending.state {
				http.Error(w, "Invalid sign-in attempt", 403)
				return
			}
			a := s.pending
			s.pending = attempt{}
			token, err := exchange(ctx, s.reg, a, r.URL.Query())
			if err != nil {
				http.Redirect(w, r, "/arena?signin=failed", 303)
				return
			}
			s.models = nil
			s.access = token
			http.Redirect(w, r, "/arena?signin=ok", 303)
			return
		}
		if r.Method != "POST" || r.Header.Get("Origin") != origin || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "Local requests only", 403)
			return
		}
		var c command
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&c) != nil {
			http.Error(w, "Invalid request", 400)
			return
		}
		if !valid {
			if c.Action != "status" || s.session != "" && (s.access != "" || s.match != nil) {
				http.Error(w, "Use the browser that opened this match or restart the local server.", 403)
				return
			}
			s.session = randomString()
			http.SetCookie(w, &http.Cookie{Name: "arena-session", Value: s.session, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
		}
		var out status
		session := s.session
		if c.Action == "recap" {
			var stop context.CancelFunc
			ctx, stop = context.WithTimeout(r.Context(), 120*time.Second)
			defer stop()
		}
		if err := s.handle(ctx, c, &out); err != nil {
			out.Error = err.Error()
		}
		if session != s.session {
			http.Error(w, "Session changed", 409)
			return
		}
		out.Roster = game.Roster
		out.Connected = s.access != ""
		out.Models = s.models
		out.ID = s.id
		if s.match != nil && c.Action != "recap" {
			v := s.match.View()
			out.Match = &v
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})
}
func (s *Server) handle(ctx context.Context, c command, out *status) error {
	switch c.Action {
	case "disconnect", "end":
		if s.cancel != nil {
			s.cancel()
		}
		s.generation++
		s.article = nil
		s.match = nil
		s.id = ""
		s.busy = false
		if c.Action == "disconnect" {
			s.pending = attempt{}
			s.models = nil
			s.access = ""
		}
		return nil
	case "login":
		reg, err := loadRegistration()
		if err != nil {
			return errors.New("Could not save registration in your local config directory.")
		}
		s.reg = reg
		s.pending, out.URL = authorize(reg)
		return nil
	case "status":
		if s.access != "" && len(s.models) == 0 {
			list, err := catalog(ctx, s.access)
			if err != nil {
				return err
			}
			s.models = list
		}
		return nil
	}
	if s.access == "" {
		return errors.New("Connect ChatGPT first.")
	}
	if c.Action == "recap" {
		return s.writeRecap(ctx, c, out)
	}
	if c.Action == "start" {
		if s.busy || s.match != nil || c.Limit < 1 || c.Limit > 200 {
			return errors.New("End the current match or choose a valid limit.")
		}
		for i, slug := range c.Models {
			if i == 0 && slug == "" {
				continue
			}
			found := false
			for _, m := range s.models {
				if m.Slug == slug {
					found = true
					break
				}
			}
			if !found {
				return errors.New("Choose an available model for each AI.")
			}
		}
		if c.FullGame {
			c.Limit = 0
		}
		var m *game.Match
		var err error
		if c.Names == [5]string{} {
			m, err = game.NewMatch(c.Models, c.Limit)
		} else {
			m, err = game.NewCastMatch(c.Models, c.Limit, c.Names)
		}
		if err != nil {
			return err
		}
		s.match = m
		s.id = randomString()
		return nil
	}
	m := s.match
	if m == nil || s.id != c.ID || m.Revision != c.Revision || s.busy {
		return errors.New("Turn changed or still running. Refresh to sync.")
	}
	if c.Action == "extend" {
		if m.Limit > 0 && m.Calls >= m.Limit {
			if c.FullGame {
				m.Limit = 0
			} else {
				m.Limit += 30
			}
		}
		return nil
	}
	t := m.View().Turn
	if c.Action != "step" || t.Seat < 0 {
		return errors.New("No pending move.")
	}
	model := m.Models[t.Seat]
	if model == "" {
		return m.Apply(game.Decision{Choice: c.Choice, Line: c.Line, Declaration: c.Declaration})
	}
	if m.Limit > 0 && m.Calls >= m.Limit {
		return errors.New("Match request cap reached.")
	}
	m.Calls++
	s.busy = true
	prompt, token := m.Prompt(), s.access
	job, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.mu.Unlock()
	text, err := s.invoke(job, token, model, prompt)
	cancel()
	s.mu.Lock()
	if s.match != m {
		return errors.New("Match ended.")
	}
	s.busy = false
	s.cancel = nil
	if err != nil {
		return err
	}
	var d game.Decision
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(text), "```json"), "```"))
	if json.Unmarshal([]byte(text), &d) != nil {
		err := errors.New("Model returned an unreadable move. Retry this turn.")
		m.NoteRejection(err)
		return err
	}
	return m.ApplyAgent(prompt, d)
}
