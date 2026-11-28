//go:build darwin || linux || windows

package ui

import (
	"context"
	"encoding/json"
	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/store"
	"github.com/altenwald/backlog/pkg/usage"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUsagePreferencesPersistAndRollback(t *testing.T) {
	p := &usagePreferences{path: filepath.Join(t.TempDir(), "prefs.json"), values: map[string]bool{}}
	if !p.enabled("Codex") {
		t.Fatal("providers should default to enabled")
	}
	if err := p.toggle("Codex"); err != nil {
		t.Fatal(err)
	}
	if p.enabled("Codex") {
		t.Fatal("toggle did not disable provider")
	}
	data, err := os.ReadFile(p.path)
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]bool
	if err = json.Unmarshal(data, &values); err != nil {
		t.Fatal(err)
	}
	if v, ok := values["usage.enabled.codex"]; !ok || v {
		t.Fatal("disabled preference not saved")
	}
	p.path = filepath.Join(p.path, "impossible.json")
	if err = p.toggle("Codex"); err == nil {
		t.Fatal("expected failed save")
	}
	if p.enabled("Codex") {
		t.Fatal("failed save changed preference")
	}
}

type testQuotaProvider struct{ calls int }

func (p *testQuotaProvider) Name() string { return "Codex" }
func (p *testQuotaProvider) Capture(context.Context) (usage.Quota, error) {
	p.calls++
	return usage.Quota{FiveHour: usage.Window{Remaining: 60, Available: true}}, nil
}
func TestDisabledProviderDoesNotCapture(t *testing.T) {
	p := &testQuotaProvider{}
	prefs := &usagePreferences{values: map[string]bool{"usage.enabled.codex": false}}
	_, err := (configuredUsageProvider{p, prefs}).Capture(context.Background())
	if err != usage.ErrUnavailable || p.calls != 0 {
		t.Fatal("disabled provider captured usage")
	}
}
func TestResidentMenuUsesLiveProjectsAndQuotaState(t *testing.T) {
	st, err := store.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err = st.CreateProject("live", "Live project", ""); err != nil {
		t.Fatal(err)
	}
	if err = st.SetActiveProject("live"); err != nil {
		t.Fatal(err)
	}
	if _, err = st.AddTask("live", model.Task{Title: "Task", Tier: model.Tier1, Size: model.SizeM}); err != nil {
		t.Fatal(err)
	}
	b := NewBacklogApp(st)
	b.usagePrefs = &usagePreferences{values: map[string]bool{}}
	b.usageMonitor = usage.NewMonitor(&testQuotaProvider{})
	b.usageMonitor.Refresh(context.Background())
	state := b.trayState()
	if state.Title != "Live project (1)" {
		t.Fatalf("summary: %s", state.Title)
	}
	foundQuota, foundQuit, foundProject := false, false, false
	for _, item := range state.Items {
		if strings.Contains(item.Title, "60% remaining") {
			foundQuota = true
		}
		if item.Title == "Quit Backlog" && item.Action != nil {
			foundQuit = true
		}
		if item.Title == "Switch Project" && len(item.Children) == 1 && item.Children[0].Checked {
			foundProject = true
		}
	}
	if !foundQuota || !foundQuit || !foundProject {
		t.Fatalf("missing live menu contents: %+v", state.Items)
	}
	missing := quotaItem("5h", usage.Window{}, false)
	zero := quotaItem("5h", usage.Window{Available: true, ResetsAt: time.Now().Add(time.Hour)}, false)
	if !strings.Contains(missing.Title, "no data") || !strings.Contains(zero.Title, "0% remaining") {
		t.Fatal("missing quota confused with exhausted quota")
	}
}
