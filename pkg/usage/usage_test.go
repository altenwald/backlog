package usage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCodexWindowDurationNotPosition(t *testing.T) {
	q, e := parseCodex([]byte(`{"rateLimitsByLimitId":{"codex":{"primary":{"usedPercent":28,"windowDurationMins":10080,"resetsAt":1900000000},"secondary":null}}}`))
	if e != nil || q.FiveHour.Available || !q.Weekly.Available || q.Weekly.Remaining != 72 {
		t.Fatalf("weekly-only quota mislabeled: %+v %v", q, e)
	}
	q, e = parseCodex([]byte(`{"rateLimits":{"primary":{"usedPercent":20,"windowDurationMins":300},"secondary":{"usedPercent":100,"windowDurationMins":10080}}}`))
	if e != nil || q.FiveHour.Remaining != 80 || !q.Weekly.Available || q.Weekly.Remaining != 0 {
		t.Fatalf("wrong quota: %+v %v", q, e)
	}
}
func TestClaudeMissingIsNotZero(t *testing.T) {
	q, e := parseClaude([]byte(`{"five_hour":{"utilization":0},"seven_day":null}`))
	if e != nil || q.FiveHour.Remaining != 100 || !q.FiveHour.Available || q.Weekly.Available {
		t.Fatalf("wrong missing window: %+v %v", q, e)
	}
	if _, e = parseClaude([]byte(`{"five_hour":{"utilization":-1}}`)); e == nil {
		t.Fatal("accepted impossible quota")
	}
}

func TestClaudeDesktopHistoryParsing(t *testing.T) {
	now := time.Now()
	nowMs := now.UnixMilli()

	// 1. Fresh sample with both 5h (6% used => 94% remaining) and weekly (1% used => 99% remaining)
	freshJSON := fmt.Sprintf(`{"version":2,"samples":[{"t":%d,"org":"org-1","u":{"fh":6,"sd":1,"xu":100}}]}`, nowMs-60000)
	q, e := parseClaudeDesktop([]byte(freshJSON), now)
	if e != nil {
		t.Fatalf("unexpected error parsing fresh desktop history: %v", e)
	}
	if !q.FiveHour.Available || q.FiveHour.Remaining != 94 {
		t.Fatalf("expected five_hour 94%% remaining, got %+v", q.FiveHour)
	}
	if !q.Weekly.Available || q.Weekly.Remaining != 99 {
		t.Fatalf("expected weekly 99%% remaining, got %+v", q.Weekly)
	}

	// 2. Sample where 5h is older than 5 hours but weekly (< 7 days) is still active
	fourHoursAgoMs := now.Add(-6 * time.Hour).UnixMilli()
	olderJSON := fmt.Sprintf(`{"version":2,"samples":[{"t":%d,"org":"org-1","u":{"fh":50,"sd":20}}]}`, fourHoursAgoMs)
	q, e = parseClaudeDesktop([]byte(olderJSON), now)
	if e != nil {
		t.Fatalf("unexpected error: %v", e)
	}
	if q.FiveHour.Available {
		t.Fatalf("five_hour should be unavailable when sample is older than 5 hours, got %+v", q.FiveHour)
	}
	if !q.Weekly.Available || q.Weekly.Remaining != 80 {
		t.Fatalf("expected weekly 80%% remaining, got %+v", q.Weekly)
	}

	// 3. Stale sample older than 7 days => ErrUnavailable
	staleMs := now.Add(-8 * 24 * time.Hour).UnixMilli()
	staleJSON := fmt.Sprintf(`{"version":2,"samples":[{"t":%d,"org":"org-1","u":{"fh":10,"sd":10}}]}`, staleMs)
	if _, e = parseClaudeDesktop([]byte(staleJSON), now); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable for stale sample, got %v", e)
	}

	// 4. Empty samples => ErrUnavailable
	if _, e = parseClaudeDesktop([]byte(`{"version":2,"samples":[]}`), now); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable for empty samples, got %v", e)
	}

	// 5. Corrupt JSON => error
	if _, e = parseClaudeDesktop([]byte(`{invalid json`), now); e == nil {
		t.Fatal("expected error for invalid json")
	}
}

func TestClaudeCaptureFallbackToDesktop(t *testing.T) {
	// Point to empty directory for Claude Code so OAuth fails
	codeDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", codeDir)

	// Set up temporary Claude Desktop directory with plan-usage-history.json
	desktopDir := t.TempDir()
	t.Setenv("CLAUDE_DESKTOP_DIR", desktopDir)

	now := time.Now()
	historyData := fmt.Sprintf(`{"version":2,"samples":[{"t":%d,"org":"org-1","u":{"fh":10,"sd":25}}]}`, now.UnixMilli())
	if err := os.WriteFile(filepath.Join(desktopDir, "plan-usage-history.json"), []byte(historyData), 0600); err != nil {
		t.Fatal(err)
	}

	c := Claude{}
	q, err := c.Capture(context.Background())
	if err != nil {
		t.Fatalf("expected capture to succeed via desktop fallback, got %v", err)
	}
	if !q.FiveHour.Available || q.FiveHour.Remaining != 90 {
		t.Fatalf("expected five_hour 90%% remaining, got %+v", q.FiveHour)
	}
	if !q.Weekly.Available || q.Weekly.Remaining != 75 {
		t.Fatalf("expected weekly 75%% remaining, got %+v", q.Weekly)
	}
}
func TestAntigravityMinimumAcrossPools(t *testing.T) {
	q, e := parseAntigravity([]byte(`{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"buckets":[{"window":"5h","remaining_fraction":0.7},{"window":"weekly","remaining_fraction":0.9}]},{"buckets":[{"window":"5h","remaining_fraction":0.3},{"window":"weekly","remaining_fraction":0.1,"disabled":true}]}]}}}`))
	if e != nil || q.FiveHour.Remaining != 30 || q.Weekly.Remaining != 90 {
		t.Fatalf("wrong pool aggregation: %+v %v", q, e)
	}
	if _, e = parseAntigravity([]byte(`{"status":"SUCCESS","response":"some model text"}`)); e == nil {
		t.Fatal("accepted model text instead of quota command")
	}
}
func TestQuotaExpiry(t *testing.T) {
	now := time.Now()
	q := Quota{CapturedAt: now, FiveHour: Window{Remaining: 80, Available: true, ResetsAt: now.Add(-time.Second)}, Weekly: Window{Remaining: 60, Available: true}}
	v := q.Visible(now)
	if v.FiveHour.Available || !v.Weekly.Available {
		t.Fatal("expired reset still displayed")
	}
	v = q.Visible(now.Add(11 * time.Minute))
	if v.Weekly.Available {
		t.Fatal("stale data still displayed")
	}
}

type fakeProvider struct {
	q   Quota
	err error
}

func (f *fakeProvider) Name() string                           { return "Test" }
func (f *fakeProvider) Capture(context.Context) (Quota, error) { return f.q, f.err }
func TestMonitorKeepsRecentSnapshotOnFailure(t *testing.T) {
	p := &fakeProvider{q: Quota{FiveHour: Window{Remaining: 50, Available: true}}}
	m := NewMonitor(p)
	m.Refresh(context.Background())
	p.err = errors.New("offline")
	m.Refresh(context.Background())
	s := m.Snapshot()
	if len(s) != 1 || s[0].FiveHour.Remaining != 50 || !s[0].FiveHour.Available {
		t.Fatal("lost recent cache")
	}
	s[0].FiveHour.Remaining = 0
	if m.Snapshot()[0].FiveHour.Remaining != 50 {
		t.Fatal("snapshot aliases internal cache")
	}
}
