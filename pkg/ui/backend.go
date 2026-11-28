//go:build darwin || linux || windows

package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/notify"
	"github.com/altenwald/backlog/pkg/scheduler"
	"github.com/altenwald/backlog/pkg/store"
	"github.com/gogpu/ui/core/dropdown"
	"github.com/gogpu/ui/theme/fluent"
	"github.com/gogpu/ui/widget"
)

type BacklogApp = preview

func NewBacklogApp(st store.Backend) *BacklogApp {
	b := &preview{store: st, tab: "Task", hideDone: true, ratio: .4, specRatio: .25, selected: -1, events: make(chan func(), 64)}
	b.refreshData()
	return b
}
func (b *preview) windowTitle() string {
	if b.store == nil {
		return "Backlog — GoGPU preview"
	}
	return "Backlog"
}
func (b *preview) statusLine() string {
	if b.status != "" {
		return b.status
	}
	if b.store == nil {
		return "Preview · sample data · changes remain in memory"
	}
	return "Backlog · " + b.activeSlug
}
func (b *preview) drainEvents() {
	for b.events != nil {
		select {
		case fn := <-b.events:
			fn()
			b.dirty = true
		default:
			return
		}
	}
}
func (b *preview) startServices() func() {
	if b.store == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.serviceContext = ctx
	b.startUsage(ctx)
	ch, unwatch := b.store.Watch()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-ch:
				if !ok {
					return
				}
				select {
				case b.events <- b.refreshData:
					b.gpu.RequestRedraw()
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	b.scheduler = scheduler.New(b.store, notify.New(), scheduler.WithOnOverdueChange(func([]scheduler.OverdueTask) { b.enqueue(ctx, func() { b.trayDirty = true }) }))
	go b.scheduler.Start(ctx)
	notify.SetClickHandler(func(slug, id string) {
		select {
		case b.events <- func() {
			if slug == "" && id == "" {
				b.showWindow()
				return
			}
			b.report(b.store.SetActiveProject(slug))
			b.selectedID = id
			b.refreshData()
			b.tab = "Task"
			b.showWindow()
		}:
			b.gpu.RequestRedraw()
		case <-ctx.Done():
		}
	})
	b.configureNetwork(ctx)
	return func() { cancel(); unwatch(); notify.SetClickHandler(nil) }
}
func (b *preview) report(err error) bool {
	if err != nil {
		b.status = err.Error()
		return false
	}
	b.status = ""
	return true
}
func (b *preview) refreshData() {
	b.trayDirty = true
	if b.store == nil {
		return
	}
	slug := b.store.GetActiveProjectSlug()
	if slug != b.activeSlug {
		b.selectedID = ""
		b.page = 0
		b.pageListOffset = 0
		b.activeSlug = slug
	}
	b.projects = b.store.ListProjects()
	if slug == "" {
		b.tasks = nil
		b.sections = nil
		b.selected = -1
		return
	}
	tasks, err := b.store.ListTasks(slug, model.TaskFilter{})
	if !b.report(err) {
		b.tasks = nil
		b.sections = nil
		b.selected = -1
		return
	}
	ordered, placements := arrangeTaskOutline(tasks)
	b.tasks = nil
	b.parents = map[int]int{}
	indices := map[string]int{}
	for i, t := range ordered {
		due := ""
		if t.DueAt != nil {
			due = t.DueAt.Local().Format("2006-01-02 15:04")
		}
		owner := t.Assignee
		if owner == "" {
			owner = "unassigned"
		}
		b.tasks = append(b.tasks, task{raw: t, title: t.Title, description: t.Description, size: string(t.Size), owner: owner, due: due, tier: int(t.Tier), done: t.Done})
		indices[t.ID] = i
	}
	for i, t := range ordered {
		b.parents[i] = -1
		if parent := placements[t.ID].AnchorID; parent != "" {
			if j, ok := indices[parent]; ok {
				b.parents[i] = j
			}
		}
	}
	b.selected = -1
	if i, ok := indices[b.selectedID]; ok {
		b.selected = i
	}
	if b.selected < 0 && len(b.tasks) > 0 {
		b.selected = 0
		b.selectedID = b.tasks[0].raw.ID
	}
	sections, err := b.store.GetSpecSections(slug, nil)
	if b.report(err) {
		b.sections = sections
	}
	if b.page >= len(b.sections) {
		b.page = 0
	}
}
func (b *preview) parentOf(i int) int {
	if b.store == nil {
		return parentOf(i)
	}
	if p, ok := b.parents[i]; ok {
		return p
	}
	return -1
}
func (b *preview) taskID(i int) string {
	if b.store != nil && i >= 0 && i < len(b.tasks) {
		return b.tasks[i].raw.ID
	}
	return fmt.Sprint(i + 1)
}
func isOverdue(t task) bool {
	if t.done || t.raw.Deprecated {
		return false
	}
	if t.raw.DueAt != nil {
		return t.raw.DueAt.Before(time.Now())
	}
	return t.due != ""
}
func (b *preview) taskDates(t task) string {
	if b.store == nil {
		return "Created 2026-11-21 10:00 · Updated 2026-11-27 16:30"
	}
	return "Created " + t.raw.InsertedAt.Local().Format("2006-01-02 15:04") + " · Updated " + t.raw.UpdatedAt.Local().Format("2006-01-02 15:04")
}
func (b *preview) setTaskDone(i int, done bool) {
	if b.store == nil {
		b.tasks[i].done = done
		return
	}
	t := b.tasks[i].raw
	_, err := b.store.UpdateTask(b.activeSlug, model.TaskUpdate{ID: t.ID, ExpectedUpdatedAt: &t.UpdatedAt, Done: &done})
	if b.report(err) {
		b.refreshData()
	}
}
func (b *preview) projectSelector() widget.Widget {
	labels := []string{}
	selected := -1
	for i, project := range b.projects {
		label := project.Name
		if project.Machine != "" {
			label = project.Machine + " / " + label
		}
		if project.Disconnected {
			label += " (offline)"
		}
		labels = append(labels, label)
		if project.Slug == b.activeSlug {
			selected = i
		}
	}
	if b.store == nil {
		labels = []string{"Backlog"}
		selected = 0
	}
	return dropdown.New(dropdown.Items(labels...), dropdown.Selected(selected), dropdown.A11yHint("Select project"), dropdown.OnChange(func(i int, _ string) {
		b.change(func() {
			if b.editor != nil {
				b.status = "Save or cancel your edits before switching projects."
				return
			}
			if b.store != nil && i >= 0 && i < len(b.projects) {
				if b.report(b.store.SetActiveProject(b.projects[i].Slug)) {
					b.refreshData()
				}
			}
		})
	}), dropdown.PainterOpt(fluent.DropdownPainter{Theme: b.theme}))
}
func (b *preview) selectedTask() (model.Task, bool) {
	if b.store == nil || b.selected < 0 || b.selected >= len(b.tasks) {
		return model.Task{}, false
	}
	return b.tasks[b.selected].raw, true
}
func (b *preview) deprecateTask() {
	if t, ok := b.selectedTask(); ok {
		v := !t.Deprecated
		_, err := b.store.UpdateTask(b.activeSlug, model.TaskUpdate{ID: t.ID, ExpectedUpdatedAt: &t.UpdatedAt, Deprecated: &v})
		if b.report(err) {
			b.refreshData()
		}
	}
}
func (b *preview) deleteTask() {
	if t, ok := b.selectedTask(); ok {
		slug := b.activeSlug
		b.confirm("Delete task "+t.Title+"?", func() error { return b.store.DeleteTask(slug, t.ID, t.UpdatedAt) })
	}
}
func (b *preview) deleteProject() {
	if b.store != nil && b.activeSlug != "" {
		slug := b.activeSlug
		b.confirm("Delete project "+slug+" and its tasks?", func() error { return b.store.DeleteProject(slug) })
	}
}
func (b *preview) sharing() {
	if b.store == nil {
		return
	}
	project, err := b.store.GetProject(b.activeSlug)
	if !b.report(err) || project == nil {
		return
	}
	if strings.Contains(project.Slug, "::") {
		b.status = "Change sharing on the owning computer."
		return
	}
	slug := project.Slug
	b.confirm(fmt.Sprintf("Set project sharing to %t?", !project.Open), func() error { return b.store.SetProjectOpen(slug, !project.Open) })
}
