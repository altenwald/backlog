package usage

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

type Antigravity struct{}

func (Antigravity) Name() string { return "Antigravity" }
func (Antigravity) Capture(ctx context.Context) (Quota, error) {
	data, e := command(ctx, "agy", "--print", "/usage", "--output-format", "json")
	if e != nil {
		return Quota{}, e
	}
	return parseAntigravity(data)
}
func parseAntigravity(data []byte) (Quota, error) {
	var r struct {
		Status  string `json:"status"`
		Command struct {
			Name string `json:"name"`
			Data struct {
				Groups []struct {
					Buckets []struct {
						Window    string   `json:"window"`
						Remaining *float64 `json:"remaining_fraction"`
						Reset     string   `json:"reset_time"`
						Disabled  bool     `json:"disabled"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if e := json.Unmarshal(data, &r); e != nil {
		return Quota{}, e
	}
	if !strings.EqualFold(r.Status, "SUCCESS") || r.Command.Name != "usage" {
		return Quota{}, ErrUnavailable
	}
	q := Quota{}
	for _, g := range r.Command.Data.Groups {
		for _, b := range g.Buckets {
			if b.Disabled || b.Remaining == nil {
				continue
			}
			pct := *b.Remaining * 100
			reset, _ := time.Parse(time.RFC3339Nano, b.Reset)
			w := remaining(&pct, reset)
			if !w.Available {
				continue
			}
			var dest *Window
			switch b.Window {
			case "5h":
				dest = &q.FiveHour
			case "weekly":
				dest = &q.Weekly
			default:
				continue
			}
			// Independent pools are not additive: show the tightest allowance.
			if !dest.Available || w.Remaining < dest.Remaining {
				*dest = w
			}
		}
	}
	if !q.FiveHour.Available && !q.Weekly.Available {
		return q, ErrUnavailable
	}
	return q, nil
}
