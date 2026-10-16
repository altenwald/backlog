package usage

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type Claude struct{}

func (Claude) Name() string { return "Claude" }
func (Claude) Capture(ctx context.Context) (Quota, error) {
	data, e := claudeCredentials(ctx)
	if e != nil {
		return Quota{}, ErrUnavailable
	}
	var credentials struct {
		OAuth struct {
			Access  string `json:"accessToken"`
			Expires int64  `json:"expiresAt"`
		} `json:"claudeAiOauth"`
	}
	if json.Unmarshal(data, &credentials) != nil || credentials.OAuth.Access == "" {
		return Quota{}, ErrUnavailable
	}
	if credentials.OAuth.Expires > 0 && time.Now().After(time.UnixMilli(credentials.OAuth.Expires)) {
		return Quota{}, ErrUnavailable
	}
	req, e := http.NewRequestWithContext(ctx, "GET", "https://api.anthropic.com/api/oauth/usage", nil)
	if e != nil {
		return Quota{}, e
	}
	req.Header.Set("Authorization", "Bearer "+credentials.OAuth.Access)
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	req.Header.Set("Accept", "application/json")
	// Never forward an account credential to a redirected host.
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return Quota{}, ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Quota{}, ErrUnavailable
	}
	body, e := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if e != nil {
		return Quota{}, e
	}
	return parseClaude(body)
}
func claudeCredentials(ctx context.Context) ([]byte, error) {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return os.ReadFile(filepath.Join(dir, ".credentials.json"))
	}
	if runtime.GOOS == "darwin" {
		return command(ctx, "security", "find-generic-password", "-s", "Claude Code-credentials", "-w")
	}
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, e := os.UserHomeDir()
		if e != nil {
			return nil, e
		}
		dir = filepath.Join(home, ".claude")
	}
	return os.ReadFile(filepath.Join(dir, ".credentials.json"))
}
func parseClaude(data []byte) (Quota, error) {
	type window struct {
		Used  *float64 `json:"utilization"`
		Reset string   `json:"resets_at"`
	}
	var r struct {
		Five *window `json:"five_hour"`
		Week *window `json:"seven_day"`
	}
	if e := json.Unmarshal(data, &r); e != nil {
		return Quota{}, e
	}
	decode := func(w *window) Window {
		if w == nil {
			return Window{}
		}
		reset, _ := time.Parse(time.RFC3339Nano, w.Reset)
		return used(w.Used, reset)
	}
	q := Quota{FiveHour: decode(r.Five), Weekly: decode(r.Week)}
	if !q.FiveHour.Available && !q.Weekly.Available {
		return q, ErrUnavailable
	}
	return q, nil
}
