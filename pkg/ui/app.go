//go:build darwin || linux || windows

// Backlog desktop and shared visual preview.
package ui

import (
	"context"
	"fmt"
	native "github.com/altenwald/backlog/pkg/desktop"
	"github.com/altenwald/backlog/pkg/scheduler"
	"github.com/altenwald/backlog/pkg/usage"
	_ "github.com/gogpu/gg/gpu"
	"github.com/gogpu/gogpu"
	"github.com/gogpu/ui/app"
	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/core/checkbox"

	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/store"
	"github.com/gogpu/ui/core/listview"
	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/core/splitview"
	"github.com/gogpu/ui/core/tabview"
	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/desktop"
	"github.com/gogpu/ui/geometry"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/theme/fluent"
	"github.com/gogpu/ui/widget"
	"log"
	"strings"
)

type task struct {
	raw                             model.Task
	title, description, size, owner string
	due                             string
	tier                            int
	done                            bool
}
type preview struct {
	pageListOffset                         float32
	tray                                   native.Tray
	scheduler                              *scheduler.Scheduler
	usageMonitor                           *usage.Monitor
	usagePrefs                             *usagePreferences
	serviceContext                         context.Context
	desktopReady, hideRequested, trayDirty bool
	store                                  store.Backend
	projects                               []*model.Project
	sections                               []model.SpecSection
	parents                                map[int]int
	status                                 string
	editor                                 *editForm
	events                                 chan func()
	selectedID                             string
	activeSlug                             string

	gpu               *gogpu.App
	ui                *app.App
	theme             *fluent.Theme
	tasks             []task
	selected          int
	filter, query     string
	tab, size         string
	tier, page        int
	hideDone, overdue bool
	ratio             float32
	specRatio         float32
	dark, dirty       bool
}

func RunPreview() {
	b := &preview{tab: "Task", hideDone: true, ratio: .40, specRatio: .25, tasks: []task{
		{model.Task{}, "Explore the new native interface", "Try the Fluent layout, select a task and switch themes.", "M", "manuel", "", 1, false},
		{model.Task{}, "Build without CGo", "Compile the preview with the same GoGPU stack as Dym Bridge.", "L", "codex", "", 1, false},
		{model.Task{}, "Preserve task dependencies", "Keep prerequisite relationships visible when migrating the task list.", "M", "manuel", "", 2, false},
		{model.Task{}, "Connect the project store", "Next step: connect this interface to the existing Backlog backend.", "L", "unassigned", "", 2, false},
		{model.Task{}, "Review keyboard navigation", "Check focus, selection and shortcuts before replacing the current UI.", "S", "unassigned", "2026-11-26", 3, false},
		{model.Task{}, "Compare the Fluent theme", "Use the same theme family already adopted by Dym Bridge.", "S", "manuel", "", 2, true},
		{model.Task{}, "Separate the visual experiment", "Keep the prototype independent of the production application.", "S", "codex", "", 3, true},
	}}
	if err := b.Run(); err != nil {
		log.Print(err)
	}
}
func (b *preview) Run() error {
	b.gpu = gogpu.NewApp(gogpu.DefaultConfig().WithTitle(b.windowTitle()).WithSize(1240, 800).WithMinSize(1180, 780))
	b.setTheme()
	b.ui = app.New(app.WithWindowProvider(b.gpu), app.WithPlatformProvider(b.gpu), app.WithEventSource(b.gpu.EventSource()), app.WithTheme(b.theme.AsTheme()))
	// Rebuild after event dispatch, never while the old widget tree handles input.
	b.gpu.OnUpdate(func(float64) {
		b.drainEvents()
		b.updateDesktop()
		if b.dirty {
			b.dirty = false
			b.rebuild()
		}
	})
	b.rebuild()
	stop := b.startServices()
	defer stop()
	defer func() {
		if b.tray != nil {
			b.tray.Close()
		}
	}()
	return desktop.Run(b.gpu, b.ui)
}
func (b *preview) setTheme() {
	accent := fluent.WithAccentColor(widget.Hex(0x527CAF))
	if b.dark {
		b.theme = fluent.NewDarkTheme(accent)
	} else {
		b.theme = fluent.NewTheme(accent)
	}
}
func (b *preview) change(fn func()) { fn(); b.dirty = true; b.gpu.RequestRedraw() }
func (b *preview) text(s string, size float32) *cellText {
	return &cellText{TextWidget: p.Text(s).FontSize(size).Color(b.theme.Colors.OnSurface).MaxLines(1), size: size, color: b.theme.Colors.OnSurface}
}
func (b *preview) muted(s string) *cellText {
	t := b.text(s, 12)
	t.color = b.theme.Colors.OnSurfaceSecond
	return t
}
func (b *preview) action(s string, filled bool, fn func()) widget.Widget {
	v := button.TextOnly
	if filled {
		v = button.Filled
	}
	return button.New(button.TextOpt(s), button.SizeOpt(button.Small), button.VariantOpt(v), button.OnClick(func() { b.change(fn) }), button.PainterOpt(fluent.ButtonPainter{Theme: b.theme}))
}
func (b *preview) rule() widget.Widget {
	return p.Box().Height(1).Background(b.theme.Colors.StrokeDefault)
}
func (b *preview) visible() []int {
	var ids []int
	for i, t := range b.tasks {
		if t.raw.Deprecated || b.hideDone && t.done || b.tier != 0 && b.tier != t.tier || b.size != "" && b.size != t.size || b.overdue && !isOverdue(t) {
			continue
		}
		if !strings.Contains(strings.ToLower(t.title), strings.ToLower(b.query)) {
			continue
		}
		ids = append(ids, i)
	}

	// Group visible children below their visible prerequisite. Hidden parents
	// do not remove matching children from the filtered result.
	visible := map[int]bool{}
	for _, i := range ids {
		visible[i] = true
	}
	ordered := []int{}
	var visit func(int)
	visit = func(i int) {
		ordered = append(ordered, i)
		for _, child := range ids {
			if b.parentOf(child) == i {
				visit(child)
			}
		}
	}
	for _, i := range ids {
		if !visible[b.parentOf(i)] {
			visit(i)
		}
	}
	return ordered
}

// Match pkg/ui/app.go: header, 40/60 split, left filters, right tabs.
func (b *preview) rebuild() {
	c := b.theme.Colors
	const toolbarHeight float32 = 28
	control := func(w widget.Widget) widget.Widget { return p.Box(w).Height(toolbarHeight) }
	projectSelect := b.projectSelector()
	header := p.HBox(
		b.text("Backlog", 18).Bold(),
		p.Box(projectSelect).Width(180).Height(toolbarHeight),
		control(b.action("Edit project", false, func() { b.editProject(false) })), control(b.action("New project", false, func() { b.editProject(true) })),
		control(b.action("Delete project", false, b.deleteProject)), control(b.action("Sharing", false, b.sharing)), control(b.action("Network", false, b.showNetwork)),
		p.Expanded(p.Box()),
		control(b.action("Light / dark", false, func() { b.dark = !b.dark; b.setTheme(); b.ui.SetTheme(b.theme.AsTheme()) })),
		control(b.action("New task", false, func() { b.editTask(true) })),
	).Gap(5).CrossAlign(p.CrossAxisCenter).Padding(10)

	open := 0
	sizes := map[string]int{}
	totals := map[string]int{}
	tiers := make([]int, 6)
	for _, t := range b.tasks {
		totals[t.size]++
		if !t.done {
			open++
			sizes[t.size]++
		}
		if !b.hideDone || !t.done {
			tiers[0]++
			if t.tier >= 1 && t.tier <= 5 {
				tiers[t.tier]++
			}
		}
	}
	chips := []widget.Widget{}
	for _, size := range []string{"XL", "L", "M", "S", "XS"} {
		if totals[size] > 0 {
			chips = append(chips, b.action(fmt.Sprintf("%s (%d)", size, sizes[size]), b.size == size, func() {
				if b.size == size {
					b.size = ""
				} else {
					b.size = size
				}
			}))
		}
	}
	tierButtons := []widget.Widget{}
	for i := 0; i <= 5; i++ {
		label := "All"
		if i > 0 {
			label = fmt.Sprintf("T%d", i)
		}
		tierButtons = append(tierButtons, p.Expanded(b.action(fmt.Sprintf("%s (%d)", label, tiers[i]), b.tier == i, func() { b.tier = i })))
	}
	search := newTextField(textfield.Placeholder("Search tasks… (Enter)"), textfield.InitialValue(b.query), textfield.OnSubmit(func(s string) { b.change(func() { b.query = s }) }), textfield.PainterOpt(fluent.TextFieldPainter{Theme: b.theme}))
	filters := p.HBox(p.Expanded(search), b.check("Overdue", b.overdue, func(v bool) { b.overdue = v }), b.check("Hide completed", b.hideDone, func(v bool) { b.hideDone = v })).Gap(6).CrossAlign(p.CrossAxisCenter)
	ids := b.visible()
	list := listview.New(listview.ItemCount(len(ids)), listview.FixedItemHeight(66), listview.Divider(false), listview.SelectionModeOpt(listview.SelectionSingle), listview.OnItemClick(func(i int) {
		if i >= 0 && i < len(ids) {
			b.change(func() { b.selected = ids[i]; b.selectedID = b.tasks[b.selected].raw.ID })
		}
	}), listview.BuildItem(func(ctx listview.ItemContext) widget.Widget {
		i := ids[ctx.Index]
		t := b.tasks[i]
		bg := c.Surface
		if i == b.selected {
			bg = c.AccentLight
		}
		meta := fmt.Sprintf("#%s · %s · %s", b.taskID(i), t.size, t.owner)
		if parent := b.parentOf(i); parent >= 0 {
			meta += fmt.Sprintf(" · Depends on #%s", b.taskID(parent))
		}
		branch := treeBranchForParent(i, ids, b.parentOf)

		if t.done {
			meta += " · Completed"
		}
		leading := []widget.Widget{}
		if len(branch.continues) > 0 {
			leading = append(leading, newTreeGutter(branch, c.OnSurfaceSecond))
		}
		var metadata widget.Widget = b.muted(meta)
		if t.due != "" {
			metadata = p.HBox(p.Expanded(metadata), b.dueLabel(t)).Gap(8).CrossAlign(p.CrossAxisCenter)
		}
		leading = append(leading, b.taskCheck(t.done, func(v bool) { b.setTaskDone(i, v) }), p.Expanded(p.VBox(b.text(t.title, 13).Bold(), metadata).Gap(5)), b.taskTierBadge(t.tier))
		row := p.HBox(leading...).Gap(6).CrossAlign(p.CrossAxisCenter).Height(66).PaddingXY(6, 8).Background(bg)

		return &treeTaskRow{BoxWidget: row, branch: branch, color: c.OnSurfaceSecond}

	}))
	var taskList widget.Widget = &taskListScroll{list}
	if len(ids) == 0 {
		taskList = p.Box(b.muted("No tasks to show. Try another filter.")).Padding(12)
	}
	left := p.VBox(b.text(fmt.Sprintf("%d open · %d total", open, len(b.tasks)), 14).Bold(), p.HBox(chips...).Gap(6), filters, p.HBox(tierButtons...).Gap(3), b.rule(), p.Expanded(taskList)).Gap(8).Padding(8)
	labels := []string{"Task", "Progress", "Specification"}
	selected := 0
	for i, label := range labels {
		if label == b.tab {
			selected = i
		}
	}
	tabs := tabview.New([]tabview.Tab{
		{Label: "Task", Content: b.detail()},
		{Label: "Progress", Content: b.progress()},
		{Label: "Specification", Content: b.specification()},
	}, tabview.SelectedIndex(selected), tabview.OnSelect(func(index int) { b.tab = labels[index] }), tabview.PainterOpt(folderTabPainter{fluent.TabViewPainter{Theme: b.theme}}))
	right := p.Box(tabs).Padding(8)

	split := newDividerSplit(splitview.First(left), splitview.Second(right), splitview.InitialRatio(b.ratio), splitview.MinFirst(440), splitview.MinSecond(480), splitview.OnRatioChange(func(r float32) { b.ratio = r }))
	b.ui.SetRoot(p.VBox(header, b.rule(), p.Expanded(split), b.rule(), b.muted(b.statusLine())).Gap(4).Padding(6).Background(c.Surface))
	b.gpu.RequestRedraw()
}
func parentOf(i int) int {
	switch i {
	case 1, 2:
		return 0
	case 3:
		return 1
	}
	return -1
}
func (b *preview) disabled(label string) widget.Widget {
	return button.New(button.TextOpt(label), button.SizeOpt(button.Small), button.Disabled(true), button.PainterOpt(fluent.ButtonPainter{Theme: b.theme}))
}
func (b *preview) check(label string, checked bool, fn func(bool)) widget.Widget {
	return checkbox.New(checkbox.LabelOpt(label), checkbox.Checked(checked), checkbox.OnToggle(func(v bool) { b.change(func() { fn(v) }) }), checkbox.PainterOpt(contrastCheckboxPainter{CheckboxPainter: fluent.CheckboxPainter{Theme: b.theme}, dark: b.dark, warning: label == "Overdue"}))
}
func (b *preview) badge(label string) widget.Widget {
	return p.Box(b.text(label, 12)).PaddingXY(8, 4).Background(b.theme.Colors.AccentLight)
}
func (b *preview) paragraph(text string) widget.Widget {
	lines := []widget.Widget{}
	for _, paragraph := range strings.Split(text, "\n") {
		line := ""
		for _, word := range strings.Fields(paragraph) {
			if len(line)+len(word) > 64 {
				lines = append(lines, b.text(line, 13))
				line = ""
			}
			if line != "" {
				line += " "
			}
			line += word
		}
		lines = append(lines, b.text(line, 13))
	}
	return p.VBox(lines...).Gap(5)
}
func (b *preview) detail() widget.Widget {
	if b.editor != nil {
		return b.formView()
	}
	if b.selected < 0 || b.selected >= len(b.tasks) {
		return p.Box(b.text("Select a task or create one.", 14)).Padding(14)
	}
	t := b.tasks[b.selected]
	action := "Complete"
	if t.done {
		action = "Reopen"
	}
	badges := []widget.Widget{b.badge(fmt.Sprintf("Tier %d", t.tier)), b.badge(t.size), b.badge(t.owner)}
	if parent := b.parentOf(b.selected); parent >= 0 {
		badges = append(badges, b.badge(fmt.Sprintf("Depends on #%s", b.taskID(parent))))
	}
	if t.due != "" {
		badges = append(badges, b.dueLabel(t))
	}
	items := []widget.Widget{b.text(fmt.Sprintf("#%s: %s", b.taskID(b.selected), t.title), 20).Bold(), p.HBox(badges...).Gap(8), b.muted(b.taskDates(t)), p.HBox(b.action(action, !t.done, func() { b.setTaskDone(b.selected, !t.done) }), b.action("Edit", false, func() { b.editTask(false) }), b.action("Deprecate", false, b.deprecateTask), b.action("Delete", false, b.deleteTask)).Gap(6), b.rule(), b.text("Description", 15).Bold(), b.paragraph(t.description)}
	if parent := b.parentOf(b.selected); parent >= 0 && !b.tasks[parent].done {
		items = append(items, b.paragraph(fmt.Sprintf("Blocked by #%s: %s", b.taskID(parent), b.tasks[parent].title)))
	}
	if t.done {
		items = append(items, b.rule(), p.VBox(b.text("Resolution", 15).Bold(), b.paragraph(t.raw.Resolution)).Gap(10).Padding(12).Background(b.theme.Colors.SurfaceSecondary))
	}
	return scrollview.New(p.VBox(items...).Gap(16).Padding(14), scrollview.ScrollStep(verticalScrollStep))
}
func (b *preview) progress() widget.Widget {
	plot := newBurnUpPlot(b.theme)
	if b.store != nil {
		plot.points = nil
		var tasks []model.Task
		for _, t := range b.tasks {
			tasks = append(tasks, t.raw)
		}
		for _, p := range CalculateBurnUpPoints(tasks) {
			plot.points = append(plot.points, burnUpPoint{p.DateLabel, p.Total, p.Completed})
		}
	}
	return plot
}
func (b *preview) specification() widget.Widget {
	if b.store != nil {
		return b.liveSpecification()
	}
	titles := []string{"Overview", "Task organization", "Desktop interface"}

	pages := []widget.Widget{}
	for i, title := range titles {
		pages = append(pages, b.pageButton(title, i))
	}
	pageList := b.pageList(pages, b.disabled("New page"))
	editor := p.VBox(p.HBox(b.disabled("Back"), b.action("Preview", true, func() {}), b.disabled("Edit"), b.disabled("Save"), b.disabled("Discard")).Gap(4), b.rule(), p.Expanded(scrollview.New(b.specDocument(), scrollview.ScrollStep(verticalScrollStep)))).Gap(18).Padding(12)
	return newDividerSplit(splitview.First(pageList), splitview.Second(editor), splitview.InitialRatio(b.specRatio), splitview.MinFirst(150), splitview.MinSecond(300), splitview.OnRatioChange(func(r float32) { b.specRatio = r }))
}

// The pinned toolkit does not apply TextWidget.Ellipsis at drawing time.
// Clip and truncate in the allocated cell, as Dym Bridge does.
type cellText struct {
	*p.TextWidget
	size  float32
	color widget.Color
	bold  bool
}

func (t *cellText) Bold() *cellText { t.bold = true; t.TextWidget.Bold(); return t }
func (t *cellText) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := t.TextWidget.Layout(ctx, constraints)
	size.Width = max(size.Width, float32(len([]rune(t.Content())))*t.size*.8+8)
	size = constraints.Constrain(size)
	t.SetBounds(geometry.FromPointSize(t.Position(), size))
	return size
}
func (t *cellText) Draw(_ widget.Context, c widget.Canvas) {
	r := t.Bounds()
	if !t.IsVisible() || r.IsEmpty() {
		return
	}
	s := t.Content()
	if c.MeasureText(s, t.size, t.bold) > r.Width() {
		runes := []rune(s)
		lo, hi := 0, len(runes)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if c.MeasureText(string(runes[:mid])+"…", t.size, t.bold) <= r.Width() {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		s = string(runes[:lo]) + "…"
	}
	c.PushClip(r)
	c.DrawText(s, r, t.size, t.color, t.bold, widget.TextAlignLeft)
	c.PopClip()
}
