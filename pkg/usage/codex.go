package usage

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"time"
)

type Codex struct{}

func (Codex) Name() string { return "Codex" }
func (Codex) Capture(ctx context.Context) (Quota, error) {
	path, e := executable("codex")
	if e != nil {
		return Quota{}, e
	}
	cmd := exec.CommandContext(ctx, path, "app-server")
	cmd.Dir = os.TempDir()
	cmd.Stderr = io.Discard
	cmd.WaitDelay = time.Second
	in, e := cmd.StdinPipe()
	if e != nil {
		return Quota{}, e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		return Quota{}, e
	}
	if e = cmd.Start(); e != nil {
		return Quota{}, e
	}
	defer func() { in.Close(); cmd.Process.Kill(); cmd.Wait() }()
	enc := json.NewEncoder(in)
	if e = enc.Encode(map[string]any{"id": 1, "method": "initialize", "params": map[string]any{"clientInfo": map[string]string{"name": "backlog_usage", "version": "1.0"}}}); e != nil {
		return Quota{}, e
	}
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	for scanner.Scan() {
		var response struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if json.Unmarshal(scanner.Bytes(), &response) != nil {
			continue
		}
		if len(response.Error) > 0 && string(response.Error) != "null" {
			return Quota{}, ErrUnavailable
		}
		switch response.ID {
		case 1:
			if e = enc.Encode(map[string]any{"method": "initialized"}); e != nil {
				return Quota{}, e
			}
			if e = enc.Encode(map[string]any{"id": 2, "method": "account/rateLimits/read"}); e != nil {
				return Quota{}, e
			}
		case 2:
			return parseCodex(response.Result)
		}
	}
	return Quota{}, ErrUnavailable
}
func parseCodex(data []byte) (Quota, error) {
	type window struct {
		Used    *float64 `json:"usedPercent"`
		Minutes int      `json:"windowDurationMins"`
		Reset   int64    `json:"resetsAt"`
	}
	type limits struct {
		Primary   *window `json:"primary"`
		Secondary *window `json:"secondary"`
	}
	var result struct {
		Limits limits            `json:"rateLimits"`
		ByID   map[string]limits `json:"rateLimitsByLimitId"`
	}
	if e := json.Unmarshal(data, &result); e != nil {
		return Quota{}, e
	}
	l := result.Limits
	if v, ok := result.ByID["codex"]; ok {
		l = v
	}
	q := Quota{}
	for _, w := range []*window{l.Primary, l.Secondary} {
		if w == nil {
			continue
		}
		reset := time.Time{}
		if w.Reset > 0 {
			reset = time.Unix(w.Reset, 0)
		}
		switch w.Minutes {
		case 300:
			q.FiveHour = used(w.Used, reset)
		case 10080:
			q.Weekly = used(w.Used, reset)
		}
	}
	if !q.FiveHour.Available && !q.Weekly.Available {
		return q, ErrUnavailable
	}
	return q, nil
}
