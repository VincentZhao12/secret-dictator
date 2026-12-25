package arena

import (
	"context"
	"encoding/json"
	"github.com/VincentZhao12/secret-hitler/backend/internal/game"
	"github.com/VincentZhao12/secret-hitler/backend/internal/models"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAuthorization(t *testing.T) {
	a, link := authorize(registration{Host: "installation"})
	u, _ := url.Parse(link)
	if u.Host != "auth.openai.com" || u.Query().Get("client_id") != dynamic || u.Query().Get("redirect_uri") != callback || u.Query().Get("code_challenge") == "" {
		t.Fatal("bad request")
	}
	if _, err := exchange(context.Background(), registration{}, a, url.Values{"state": {"wrong"}}); err == nil {
		t.Fatal("accepted wrong state")
	}
	a.until = time.Now().Add(-time.Minute)
	if _, err := exchange(context.Background(), registration{}, a, url.Values{"state": {a.state}}); err == nil {
		t.Fatal("accepted expired state")
	}
}
func TestResponseStream(t *testing.T) {
	delta := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n"
	if _, err := readStream(strings.NewReader(delta)); err == nil {
		t.Fatal("partial output")
	}
	if got, err := readStream(strings.NewReader(delta + "data: {\"type\":\"response.completed\"}\n")); err != nil || got != "hello" {
		t.Fatal(got, err)
	}
}

func TestWatchCompleteMatch(t *testing.T) {
	slugs := [5]string{"a", "b", "c", "d", "e"}
	s := &Server{access: "stub"}
	for _, slug := range slugs {
		s.models = append(s.models, Model{Slug: slug})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	run := func(c command) error { return s.handle(context.Background(), c, &status{}) }
	if err := run(command{Action: "start", Models: slugs, Limit: 1}); err != nil {
		t.Fatal(err)
	}
	if run(command{Action: "recap", ID: s.id}) == nil {
		t.Fatal("live match recap allowed")
	}
	calls := 0
	s.invoke = func(_ context.Context, token, model, prompt string) (string, error) {
		calls++
		if token != "stub" || slugs[s.match.View().Turn.Seat] != model {
			t.Fatal("wrong provider or seat")
		}
		var input struct {
			Legal      []string `json:"legal_choices"`
			Task       string
			Transcript []string `json:"public_transcript"`
		}
		if err := json.Unmarshal([]byte(prompt[strings.LastIndex(prompt, "\n")+1:]), &input); err != nil {
			t.Fatal(err)
		}
		if calls == 1 {
			return "invalid", nil
		}
		if calls == 3 && !strings.Contains(strings.Join(input.Transcript, " "), "challenge") {
			t.Fatal("missing public history")
		}
		response, _ := json.Marshal(map[string]string{"choice": input.Legal[0], "line": "challenge", "remember": "PRIVATE_NOTE"})
		return string(response), nil
	}
	step := func() error { return run(command{Action: "step", ID: s.id, Revision: s.match.Revision}) }
	if step() == nil || s.match.Revision != 0 || step() == nil || calls != 1 {
		t.Fatal("invalid response committed or cap bypassed")
	}
	for calls < 400 {
		v := s.match.View()
		data, _ := json.Marshal(v)
		if (v.Phase != models.GameOver && (strings.Contains(string(data), "PRIVATE_NOTE") || v.Trace != nil)) || v.Turn.Options != nil || v.Turn.Cards != nil {
			t.Fatal("private data visible")
		}
		if v.Phase == models.GameOver {
			written := 0
			s.invoke = func(_ context.Context, token, model, prompt string) (string, error) {
				written++
				if model != "a" || !strings.Contains(prompt, "challenge") || !strings.Contains(prompt, "discardsInOrder") || strings.Contains(prompt, "PRIVATE_NOTE") || strings.Contains(prompt, "your_observations") {
					t.Fatal("wrong writer perspective")
				}
				story := recap{Headline: "A reversal", Lead: "The lead", Closing: "A closing", Scenes: []scene{{1, 1, "A deal", "A move"}, {len(v.Report), 0, "The vote", "The end"}}}
				data, _ := json.Marshal(story)
				return string(data), nil
			}
			for range 2 {
				out := status{}
				if err := s.handle(context.Background(), command{Action: "recap", ID: s.id}, &out); err != nil || out.Article == nil || out.Article.Model != "a" {
					t.Fatal("missing recap", err)
				}
			}
			if written != 1 {
				t.Fatal("recap requested twice")
			}
			if len(v.Trace) != calls-1 || !strings.Contains(v.Trace[1].Prompt, "challenge") {
				t.Fatal("missing trace")
			}
			for _, p := range v.Players {
				if p.Role == models.RoleHidden {
					t.Fatal("missing reveal")
				}
			}
			return
		}
		for _, p := range v.Players {
			if p.Role != models.RoleHidden {
				t.Fatal("role exposed")
			}
		}
		if v.Calls == v.Limit {
			if err := run(command{Action: "extend", FullGame: true, ID: s.id, Revision: v.Revision}); err != nil {
				t.Fatal(err)
			}
		}
		if s.match.Limit != 0 {
			t.Fatal("full game should have no cap")
		}
		if err := step(); err != nil {
			t.Fatal(err)
		}
		if run(command{Action: "step", ID: s.id, Revision: v.Revision}) == nil {
			t.Fatal("duplicate submission")
		}
	}
	t.Fatal("did not finish")
}

func TestReportCitations(t *testing.T) {
	r := replay{}
	if _, err := r.prompt(); err == nil {
		t.Fatal("empty archive accepted")
	}
	const article = `{"headline":"H","lead":"L","closing":"X","scenes":[{"round":1,"line":42,"title":"T","body":"B"},{"round":2,"title":"T","body":"B"}]}`
	if _, err := parseRecap(article, "test", r); err == nil {
		t.Fatal("invented round accepted")
	}
	if _, err := parseRecap("not JSON", "test", r); err == nil {
		t.Fatal("malformed response accepted")
	}
	r.Report = make([]game.RoundRecord, 2)
	if a, err := parseRecap(article, "test", r); err != nil || a.Scenes[0].Line != 0 {
		t.Fatal("invented line retained")
	}
}
