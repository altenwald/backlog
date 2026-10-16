package usage

import (
	"context"
	"errors"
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
