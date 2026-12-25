// Package arena hosts local, user-authorized ChatGPT matches.
package arena

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	origin   = "http://127.0.0.1:8081"
	callback = origin + "/auth/callback"
	issuer   = "https://auth.openai.com"
	resource = "https://api.openai.com/v1"
	dynamic  = "dynamic_agent_client"
)

type registration struct{ Host, Client, Subject string }
type attempt struct {
	state, nonce, verifier string
	until                  time.Time
}
type credentials struct {
	Access string `json:"access_token"`
	ID     string `json:"id_token"`
	Scope  string `json:"scope"`
}
type Model struct {
	Slug       string `json:"slug"`
	Name       string `json:"display_name"`
	Visibility string `json:"visibility"`
}

func randomString() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Persist only the installation and registration. Bearer credentials stay
// in memory until disconnect or server exit.
func registrationFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "SecretDictator")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "registration.json"), nil
}
func (reg registration) save() error {
	file, err := registrationFile()
	if err != nil {
		return err
	}
	data, err := json.Marshal(reg)
	if err != nil {
		return err
	}
	if err = os.WriteFile(file+".tmp", data, 0600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}
func loadRegistration() (registration, error) {
	var reg registration
	file, err := registrationFile()
	if err != nil {
		return reg, err
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		b := make([]byte, 16)
		if _, err = rand.Read(b); err != nil {
			return reg, err
		}
		b[6] = b[6]&15 | 64
		b[8] = b[8]&63 | 128
		reg.Host = fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
		return reg, reg.save()
	}
	if err != nil {
		return reg, err
	}
	err = json.Unmarshal(data, &reg)
	return reg, err
}
func authorize(reg registration) (attempt, string) {
	a := attempt{randomString(), randomString(), randomString(), time.Now().Add(10 * time.Minute)}
	digest := sha256.Sum256([]byte(a.verifier))
	q := url.Values{
		"redirect_uri": {callback}, "response_type": {"code"}, "state": {a.state}, "nonce": {a.nonce},
		"scope":    {"openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"},
		"resource": {resource}, "ext_agent_host_id": {reg.Host}, "code_challenge_method": {"S256"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])},
	}
	if reg.Client == "" {
		q.Set("client_id", dynamic)
		q.Set("agent_name_hint", "Secret Dictator")
	} else {
		q.Set("client_id", reg.Client)
	}
	return a, issuer + "/api/accounts/authorize?" + q.Encode()
}
func exchange(ctx context.Context, reg registration, a attempt, q url.Values) (string, error) {
	if a.state == "" || q.Get("state") != a.state || time.Now().After(a.until) || q.Get("code") == "" || q.Get("error") != "" {
		return "", errors.New("sign-in canceled or expired")
	}
	client := q.Get("client_id")
	if client == "" {
		client = reg.Client
	}
	if client == "" || client == dynamic || (reg.Client != "" && client != reg.Client) {
		return "", errors.New("invalid registration")
	}
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {client}, "code": {q.Get("code")}, "code_verifier": {a.verifier}, "redirect_uri": {callback}, "resource": {resource}}
	req, err := http.NewRequestWithContext(ctx, "POST", issuer+"/api/accounts/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var tok credentials
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&tok) != nil {
		return "", errors.New("token exchange failed")
	}
	keys := oidc.NewRemoteKeySet(ctx, issuer+"/.well-known/jwks.json")
	id, err := oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: client}).Verify(ctx, tok.ID)
	if err != nil || id.Nonce != a.nonce || id.Subject == "" || (reg.Subject != "" && id.Subject != reg.Subject) {
		return "", errors.New("invalid identity")
	}
	reg.Client = client
	reg.Subject = id.Subject
	if err = reg.save(); err != nil {
		return "", err
	}
	if tok.Access == "" || !slices.Contains(strings.Fields(tok.Scope), "chatgpt.tokens.use.direct") {
		return "", errors.New("plan permission missing")
	}
	return tok.Access, nil
}

func request(ctx context.Context, access, path string, body []byte) (io.ReadCloser, error) {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, resource+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("OpenAI did not respond. Check your connection or retry.")
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		switch resp.StatusCode {
		case 401, 403:
			return nil, errors.New("ChatGPT access expired or denied. Sign in again.")
		case 429:
			return nil, errors.New("Rate or usage limit reached. Check Manage usage before retrying.")
		}
		return nil, fmt.Errorf("OpenAI returned HTTP %d. Check model access.", resp.StatusCode)
	}
	return resp.Body, nil
}
func catalog(ctx context.Context, access string) ([]Model, error) {
	body, err := request(ctx, access, "/models", nil)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var result struct{ Models []Model }
	if err = json.NewDecoder(body).Decode(&result); err != nil {
		return nil, err
	}
	var models []Model
	for _, m := range result.Models {
		if m.Visibility == "list" && m.Slug != "" {
			models = append(models, m)
		}
	}
	if len(models) == 0 {
		return nil, errors.New("No models available for this plan.")
	}
	return models, nil
}
func infer(ctx context.Context, access, model, prompt string) (string, error) {
	payload, _ := json.Marshal(map[string]any{"model": model, "store": false, "stream": true, "input": []map[string]string{{"role": "user", "content": prompt}}})
	body, err := request(ctx, access, "/responses", payload)
	if err != nil {
		return "", err
	}
	defer body.Close()
	return readStream(body)
}
func readStream(body io.Reader) (string, error) {
	scanner := bufio.NewScanner(io.LimitReader(body, 4<<20))
	scanner.Buffer(nil, 1<<20)
	var text strings.Builder
	for scanner.Scan() {
		line, ok := strings.CutPrefix(scanner.Text(), "data:")
		if !ok {
			continue
		}
		var event struct{ Type, Delta string }
		if json.Unmarshal([]byte(line), &event) != nil {
			continue
		}
		switch event.Type {
		case "response.output_text.delta":
			text.WriteString(event.Delta)
		case "response.completed":
			if text.Len() > 0 {
				return text.String(), nil
			}
		case "response.failed", "response.incomplete", "error":
			return "", errors.New("Model response failed. No move applied.")
		}
	}
	return "", errors.New("Incomplete response. No move applied.")
}
