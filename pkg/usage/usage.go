// Package usage captures subscription quotas without depending on the GUI.
package usage

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"
)

var ErrUnavailable = errors.New("usage unavailable")

type Window struct {
	Remaining float64   `json:"remaining"`
	Available bool      `json:"available"`
	ResetsAt  time.Time `json:"resets_at,omitempty"`
}
type Balance struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
}
type Quota struct {
	Balances   []Balance `json:"balances,omitempty"`
	FiveHour   Window    `json:"five_hour"`
	Weekly     Window    `json:"weekly"`
	CapturedAt time.Time `json:"captured_at"`
}
type Provider interface {
	Name() string
	Capture(context.Context) (Quota, error)
}
type Snapshot struct {
	Name string `json:"name"`
	Quota
}

func remaining(value *float64, reset time.Time) Window {
	if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) || *value < 0 || *value > 100 {
		return Window{}
	}
	return Window{Remaining: *value, Available: true, ResetsAt: reset}
}
func used(value *float64, reset time.Time) Window {
	if value == nil {
		return Window{}
	}
	r := 100 - *value
	return remaining(&r, reset)
}

// Visible never treats missing, expired, or stale data as an exhausted allowance.
func (q Quota) Visible(now time.Time) Quota {
	if q.CapturedAt.IsZero() || now.Sub(q.CapturedAt) > 10*time.Minute {
		q.Balances = nil
		q.FiveHour.Available = false
		q.Weekly.Available = false
	}
	for _, w := range []*Window{&q.FiveHour, &q.Weekly} {
		if !w.ResetsAt.IsZero() && !now.Before(w.ResetsAt) {
			w.Available = false
		}
	}
	return q
}

// Monitor owns polling and cached snapshots. Capture never runs on the UI thread.
type Monitor struct {
	providers []Provider
	mu        sync.RWMutex
	snapshots []Snapshot
	wake      chan struct{}
}

func NewMonitor(providers ...Provider) *Monitor {
	m := &Monitor{providers: providers, wake: make(chan struct{}, 1)}
	for _, p := range providers {
		m.snapshots = append(m.snapshots, Snapshot{Name: p.Name()})
	}
	return m
}
func (m *Monitor) Snapshot() []Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := append([]Snapshot(nil), m.snapshots...)
	for i := range out {
		out[i].Quota = out[i].Quota.Visible(time.Now())
	}
	return out
}
func (m *Monitor) Refresh(ctx context.Context) {
	var wg sync.WaitGroup
	for i, p := range m.providers {
		wg.Add(1)
		go func(i int, p Provider) {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			q, e := p.Capture(c)
			if e == nil {
				q.CapturedAt = time.Now()
				m.mu.Lock()
				m.snapshots[i].Quota = q
				m.mu.Unlock()
			}
		}(i, p)
	}
	wg.Wait()
}
func (m *Monitor) Run(ctx context.Context, changed func()) {
	for {
		m.Refresh(ctx)
		if ctx.Err() != nil {
			return
		}
		changed()
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Minute):
		case <-m.wake:
		}
	}
}

// RequestRefresh wakes the polling loop without starting overlapping captures.
func (m *Monitor) RequestRefresh() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}
func DefaultProviders() []Provider { return []Provider{Codex{}, Claude{}, Antigravity{}, DeepSeek{}} }
