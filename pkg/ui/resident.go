//go:build darwin || linux || windows

package ui

import (
	"context"
	"encoding/json"
	"fmt"
	native "github.com/altenwald/backlog/pkg/desktop"
	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/notify"
	"github.com/altenwald/backlog/pkg/usage"
	"github.com/gogpu/gogpu"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type usagePreferences struct {
	sync.RWMutex
	path   string
	values map[string]bool
}

func loadUsagePreferences() *usagePreferences {
	dir, _ := os.UserConfigDir()
	p := &usagePreferences{path: filepath.Join(dir, "backlog", "desktop.json"), values: map[string]bool{}}
	data, err := os.ReadFile(p.path)
	if os.IsNotExist(err) {
		legacyDir := dir
		if runtime.GOOS == "darwin" {
			home, _ := os.UserHomeDir()
			legacyDir = filepath.Join(home, "Library", "Preferences")
		}
		data, _ = os.ReadFile(filepath.Join(legacyDir, "fyne", "com.altenwald.backlog", "preferences.json"))
	}
	// Decode individually: legacy preferences also contain strings and numbers.
	var values map[string]json.RawMessage
	if json.Unmarshal(data, &values) == nil {
		for k, v := range values {
			var enabled bool
			if strings.HasPrefix(k, "usage.enabled.") && json.Unmarshal(v, &enabled) == nil {
				p.values[k] = enabled
			}
		}
	}
	return p
}
func (p *usagePreferences) enabled(name string) bool {
	p.RLock()
	defer p.RUnlock()
	v, ok := p.values["usage.enabled."+strings.ToLower(name)]
	return !ok || v
}
func (p *usagePreferences) toggle(name string) error {
	p.Lock()
	defer p.Unlock()
	key := "usage.enabled." + strings.ToLower(name)
	old, exists := p.values[key]
	p.values[key] = exists && !old
	data, err := json.MarshalIndent(p.values, "", "  ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(p.path), 0700)
	}
	if err == nil {
		err = os.WriteFile(p.path+".tmp", data, 0600)
	}
	if err == nil {
		err = os.Rename(p.path+".tmp", p.path)
	}
	if err != nil {
		if exists {
			p.values[key] = old
		} else {
			delete(p.values, key)
		}
	}
	return err
}

type configuredUsageProvider struct {
	usage.Provider
	prefs *usagePreferences
}

func (p configuredUsageProvider) Capture(ctx context.Context) (usage.Quota, error) {
	if !p.prefs.enabled(p.Name()) {
		return usage.Quota{}, usage.ErrUnavailable
	}
	return p.Provider.Capture(ctx)
}
func (b *preview) startUsage(ctx context.Context) {
	b.usagePrefs = loadUsagePreferences()
	providers := usage.DefaultProviders()
	for i, p := range providers {
		providers[i] = configuredUsageProvider{p, b.usagePrefs}
	}
	b.usageMonitor = usage.NewMonitor(providers...)
	go b.usageMonitor.Run(ctx, func() { b.enqueue(ctx, func() { b.trayDirty = true }) })
}
func (b *preview) showWindow() {
	if w := b.gpu.PrimaryWindow(); w != nil {
		w.Show()
	}
	b.gpu.RequestRedraw()
}
func (b *preview) quit() {
	if b.tray != nil {
		b.tray.Close()
		b.tray = nil
	}
	b.gpu.Quit()
}

// The native close callback runs under the window lock; hide on the next
// update so Hide does not acquire that same lock recursively.
func (b *preview) requestHide() bool { b.hideRequested = true; b.gpu.RequestRedraw(); return false }
func (b *preview) updateDesktop() {
	if b.store == nil {
		return
	}
	if !b.desktopReady {
		b.desktopReady = true
		tray, available, err := native.Install(createBacklogLineLogo(18), b.trayState())
		if err != nil {
			b.status = "Desktop integration: " + err.Error()
			b.dirty = true
		}
		b.tray = tray
		if available {
			b.gpu.PrimaryWindow().SetOnClose(b.requestHide)
		}
		b.gpu.SetMenu(gogpu.NewMenu())
		if resident, ok := b.tray.(interface{ OnReopen(func()) }); ok {
			resident.OnReopen(b.queueDesktop(b.showWindow))
		}
		if menu := b.gpu.GetSystemMenu(gogpu.SystemMenuApplication); menu != nil {
			menu.AddItem(gogpu.MenuItem{Title: "Open Backlog", Action: b.queueDesktop(b.showWindow)})
			if opener, ok := b.tray.(interface{ ShowMenu() }); ok {
				menu.AddItem(gogpu.MenuItem{Title: "Projects and quotas…", Action: b.queueDesktop(opener.ShowMenu)})
			}
			menu.AddItem(gogpu.MenuItem{Title: "Quit Backlog", Role: gogpu.RoleQuit, Action: b.queueDesktop(b.quit)})
		}
	}
	if b.hideRequested {
		b.hideRequested = false
		if w := b.gpu.PrimaryWindow(); w != nil {
			w.Hide()
		}
	}
	if tray, ok := b.tray.(interface{ Flush() }); ok {
		tray.Flush()
	}
	if b.trayDirty && b.tray != nil {
		b.trayDirty = false
		b.tray.Update(b.trayState())
	}
}
func (b *preview) queueDesktop(fn func()) func() { return func() { b.enqueue(b.serviceContext, fn) } }
func (b *preview) openTask(slug, id string) {
	if !b.report(b.store.SetActiveProject(slug)) {
		return
	}
	b.refreshData()
	b.selectedID = id
	b.refreshData()
	b.tab = "Task"
	b.showWindow()
}
func quotaItem(label string, w usage.Window, weekly bool) native.Item {
	text := label + " — no data"
	if w.Available {
		text = fmt.Sprintf("%s — %.0f%% remaining", label, w.Remaining)
		if !w.ResetsAt.IsZero() {
			text += " · resets " + w.ResetsAt.Local().Format("Mon 15:04")
		}
	}
	return native.Item{Title: text, Disabled: true, Image: native.QuotaImage(w.Remaining, w.Available, weekly)}
}
func (b *preview) trayState() native.State {
	s := native.State{Title: "Backlog", Tooltip: "Backlog — projects, reminders and AI quotas"}
	add := func(title string, fn func()) native.Item {
		return native.Item{Title: title, Action: b.queueDesktop(fn)}
	}
	s.Items = []native.Item{add("Open Backlog", b.showWindow), add("New Task…", func() { b.showWindow(); b.editTask(true) })}
	var projects []native.Item
	for _, p := range b.projects {
		slug := p.Slug
		open, total := 0, 0
		if summary, err := b.store.GetSummary(slug); err == nil && summary != nil {
			open, total = summary.OpenTasks, summary.TotalTasks
		}
		label := fmt.Sprintf("%s (%d)", p.Name, open)
		entry := add(label, func() { b.report(b.store.SetActiveProject(slug)); b.refreshData(); b.showWindow() })
		entry.Checked = slug == b.activeSlug
		projects = append(projects, entry)
		if entry.Checked {
			s.Title = label
			s.Tooltip = fmt.Sprintf("Backlog — [%s] %d/%d pending tasks", p.Name, open, total)
		}
	}
	s.Items = append(s.Items, native.Item{Title: "Switch Project", Children: projects, Disabled: len(projects) == 0})
	var overdue []native.Item
	if b.scheduler != nil {
		for _, t := range b.scheduler.OverdueTasks() {
			slug, id := t.ProjectSlug, t.Task.ID
			overdue = append(overdue, add(fmt.Sprintf("[%s] #%s: %s · %s", t.ProjectName, t.Task.ID, t.Task.Title, t.DueAt.Local().Format("02 Jan 15:04")), func() { b.openTask(slug, id) }))
		}
	}
	if len(overdue) > 0 {
		s.Title += fmt.Sprintf(" ⚠︎%d", len(overdue))
		s.Tooltip += fmt.Sprintf(" · %d overdue", len(overdue))
	}
	s.Items = append(s.Items, native.Item{Title: fmt.Sprintf("Overdue (%d)", len(overdue)), Children: overdue, Disabled: len(overdue) == 0}, native.Item{Separator: true})
	if b.usageMonitor != nil {
		for _, snapshot := range b.usageMonitor.Snapshot() {
			enabled := b.usagePrefs.enabled(snapshot.Name)
			title := snapshot.Name
			if !enabled {
				title += " (disabled)"
			}
			s.Items = append(s.Items, native.Item{Title: title, Disabled: true})
			if enabled && snapshot.Name == "DeepSeek" {
				if len(snapshot.Balances) == 0 {
					s.Items = append(s.Items, native.Item{Title: "Balance — no data", Disabled: true})
				}
				for _, balance := range snapshot.Balances {
					s.Items = append(s.Items, native.Item{Title: fmt.Sprintf("Balance — %s %s", balance.Amount, balance.Currency), Disabled: true})
				}
			} else if enabled {
				s.Items = append(s.Items, quotaItem("5h", snapshot.FiveHour, false), quotaItem("Weekly", snapshot.Weekly, true))
			}
		}
	}
	var prefs []native.Item
	for _, p := range usage.DefaultProviders() {
		name := p.Name()
		entry := add(name, func() {
			if b.report(b.usagePrefs.toggle(name)) {
				b.usageMonitor.RequestRefresh()
			}
			b.trayDirty = true
		})
		entry.Checked = b.usagePrefs.enabled(name)
		prefs = append(prefs, entry)
	}
	s.Items = append(s.Items, add("Refresh quotas", func() { b.usageMonitor.RequestRefresh() }), native.Item{Title: "Quota providers", Children: prefs}, native.Item{Separator: true}, add("Test notification", func() {
		go func() {
			err := notify.New().NotifyHuman("", "Notification test", model.Task{ID: "test-" + fmt.Sprint(time.Now().UnixNano()), Title: "Backlog notifications are working.", Tier: model.Tier1})
			if err != nil {
				b.enqueue(b.serviceContext, func() { b.status = err.Error() })
			}
		}()
	}), add("Quit Backlog", b.quit))
	return s
}
