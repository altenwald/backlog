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
	// 1. Try Claude Code (OAuth API) first if credentials are valid and unexpired.
	if q, err := captureClaudeCode(ctx); err == nil {
		return q, nil
	}

	// 2. Fallback to Claude Desktop's local plan-usage-history.json.
	if q, err := captureClaudeDesktop(time.Now()); err == nil {
		return q, nil
	}

	return Quota{}, ErrUnavailable
}

func captureClaudeCode(ctx context.Context) (Quota, error) {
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
		out, err := command(ctx, "security", "find-generic-password", "-s", "Claude Code-credentials", "-w")
		if err == nil && len(out) > 0 {
			return out, nil
		}
		// If temporary or custom keychains shadow the search list, try the user login keychain explicitly.
		home, errHome := os.UserHomeDir()
		if errHome == nil {
			loginKC := filepath.Join(home, "Library", "Keychains", "login.keychain-db")
			if _, statErr := os.Stat(loginKC); statErr == nil {
				return command(ctx, "security", "find-generic-password", "-s", "Claude Code-credentials", "-w", loginKC)
			}
		}
		return out, err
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

func captureClaudeDesktop(now time.Time) (Quota, error) {
	path := claudeDesktopHistoryPath()
	if path == "" {
		return Quota{}, ErrUnavailable
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Quota{}, ErrUnavailable
	}
	return parseClaudeDesktop(data, now)
}

func claudeDesktopHistoryPath() string {
	if dir := os.Getenv("CLAUDE_DESKTOP_DIR"); dir != "" {
		return filepath.Join(dir, "plan-usage-history.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Claude", "plan-usage-history.json")
	case "windows":
		appData := os.Getenv("APPDATA")
		if appData != "" {
			return filepath.Join(appData, "Claude", "plan-usage-history.json")
		}
		return filepath.Join(home, "AppData", "Roaming", "Claude", "plan-usage-history.json")
	default:
		configDir := os.Getenv("XDG_CONFIG_HOME")
		if configDir != "" {
			return filepath.Join(configDir, "Claude", "plan-usage-history.json")
		}
		return filepath.Join(home, ".config", "Claude", "plan-usage-history.json")
	}
}

func parseClaudeDesktop(data []byte, now time.Time) (Quota, error) {
	type sample struct {
		T   int64  `json:"t"`
		Org string `json:"org"`
		U   struct {
			FH *float64 `json:"fh"`
			SD *float64 `json:"sd"`
		} `json:"u"`
	}
	var h struct {
		Version int      `json:"version"`
		Samples []sample `json:"samples"`
	}
	if err := json.Unmarshal(data, &h); err != nil {
		return Quota{}, err
	}
	if len(h.Samples) == 0 {
		return Quota{}, ErrUnavailable
	}
	s := h.Samples[len(h.Samples)-1]
	if s.T <= 0 {
		return Quota{}, ErrUnavailable
	}
	sampleTime := time.UnixMilli(s.T)
	if now.Before(sampleTime) {
		if sampleTime.Sub(now) > time.Minute {
			return Quota{}, ErrUnavailable
		}
		sampleTime = now
	}

	age := now.Sub(sampleTime)
	var q Quota
	if age < 5*time.Hour && s.U.FH != nil {
		q.FiveHour = used(s.U.FH, sampleTime.Add(5*time.Hour))
	}
	if age < 7*24*time.Hour && s.U.SD != nil {
		q.Weekly = used(s.U.SD, sampleTime.Add(7*24*time.Hour))
	}

	if !q.FiveHour.Available && !q.Weekly.Available {
		return q, ErrUnavailable
	}
	return q, nil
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
