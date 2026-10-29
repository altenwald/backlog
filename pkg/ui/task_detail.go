package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/altenwald/backlog/pkg/model"
)

type TaskDetailCallbacks struct {
	OnToggleDone func(taskID string, done bool)
	OnEdit       func(task model.Task)
	OnDelete     func(taskID string)
	OnDeprecate  func(taskID string, deprecated bool)
}

type TaskDetailView struct {
	Container   *fyne.Container
	placeholder *fyne.Container
	contentWrap *fyne.Container

	titleLabel    *widget.Label
	toggleDoneBtn *widget.Button
	deprecateBtn  *widget.Button
	editBtn       *widget.Button
	deleteBtn     *widget.Button

	badgesRow   *fyne.Container
	timeLabel   *widget.Label
	descContent *fyne.Container
	resBox      *fyne.Container
	resContent  *fyne.Container

	currentTask *model.Task
	callbacks   TaskDetailCallbacks
}

func NewTaskDetailView(callbacks TaskDetailCallbacks) *TaskDetailView {
	dv := &TaskDetailView{
		callbacks: callbacks,
	}

	// Placeholder when no task is selected
	icon := widget.NewIcon(theme.DocumentIcon())
	msg := widget.NewLabelWithStyle("Select a task to inspect details", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	hint := widget.NewLabelWithStyle("Choose a task from the list to see its context and next steps.", fyne.TextAlignCenter, fyne.TextStyle{})
	dv.placeholder = container.NewCenter(container.NewVBox(icon, msg, hint))

	// Title
	dv.titleLabel = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	dv.titleLabel.Wrapping = fyne.TextWrapWord
	dv.titleLabel.SizeName = sizeNameTaskTitle

	// Action buttons
	dv.toggleDoneBtn = widget.NewButtonWithIcon("Complete", theme.ConfirmIcon(), func() {
		if dv.currentTask != nil && dv.callbacks.OnToggleDone != nil {
			dv.callbacks.OnToggleDone(dv.currentTask.ID, !dv.currentTask.Done)
		}
	})

	dv.deprecateBtn = widget.NewButtonWithIcon("Deprecate", theme.WarningIcon(), func() {
		if dv.currentTask != nil && dv.callbacks.OnDeprecate != nil {
			dv.callbacks.OnDeprecate(dv.currentTask.ID, !dv.currentTask.Deprecated)
		}
	})
	dv.deprecateBtn.Importance = widget.LowImportance

	dv.editBtn = widget.NewButtonWithIcon("Edit", theme.DocumentCreateIcon(), func() {
		if dv.currentTask != nil && dv.callbacks.OnEdit != nil {
			dv.callbacks.OnEdit(*dv.currentTask)
		}
	})
	dv.editBtn.Importance = widget.LowImportance

	dv.deleteBtn = widget.NewButtonWithIcon("Delete", theme.DeleteIcon(), func() {
		if dv.currentTask != nil && dv.callbacks.OnDelete != nil {
			dv.callbacks.OnDelete(dv.currentTask.ID)
		}
	})
	dv.deleteBtn.Importance = widget.LowImportance

	btnBar := container.New(layout.NewRowWrapLayout(), dv.toggleDoneBtn, dv.editBtn, dv.deprecateBtn, dv.deleteBtn)

	// Badges row & dates
	dv.badgesRow = container.New(layout.NewRowWrapLayout())
	dv.timeLabel = widget.NewLabel("")
	dv.timeLabel.Wrapping = fyne.TextWrapWord
	dv.timeLabel.Importance = widget.LowImportance

	// Body content
	dv.descContent = container.NewVBox()

	dv.resContent = container.NewVBox()
	resHeading := widget.NewLabelWithStyle("Resolution", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	resBg := canvas.NewRectangle(theme.ButtonColor())
	resBg.CornerRadius = 8
	dv.resBox = container.NewStack(resBg, container.NewPadded(container.NewVBox(resHeading, dv.resContent)))

	scrollableBody := container.NewVBox(
		widget.NewLabelWithStyle("Description", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		dv.descContent,
		widget.NewSeparator(),
		dv.resBox,
	)

	topArea := container.NewVBox(
		withInset(dv.titleLabel, 9),
		dv.badgesRow,
		dv.timeLabel,
		btnBar,
		widget.NewSeparator(),
	)

	dv.contentWrap = container.NewStack(container.NewVScroll(container.NewPadded(container.NewVBox(topArea, scrollableBody))))
	dv.contentWrap.Hide()

	dv.Container = container.NewStack(dv.placeholder, dv.contentWrap)

	return dv
}

func (dv *TaskDetailView) CurrentTask() *model.Task {
	return dv.currentTask
}

func (dv *TaskDetailView) Clear() {
	dv.currentTask = nil
	dv.contentWrap.Hide()
	dv.placeholder.Show()
	dv.Container.Refresh()
}

func (dv *TaskDetailView) ShowTask(task model.Task) {
	dv.currentTask = &task
	dv.placeholder.Hide()
	dv.contentWrap.Show()

	// Title & action buttons
	if task.Done {
		dv.toggleDoneBtn.SetText("Reopen")
		dv.toggleDoneBtn.SetIcon(theme.ViewRefreshIcon())
		dv.toggleDoneBtn.Importance = widget.LowImportance
	} else {
		dv.toggleDoneBtn.SetText("Complete")
		dv.toggleDoneBtn.SetIcon(theme.ConfirmIcon())
		dv.toggleDoneBtn.Importance = widget.HighImportance
	}

	if task.Deprecated {
		dv.deprecateBtn.SetText("Restore")
		dv.deprecateBtn.Importance = widget.LowImportance
	} else {
		dv.deprecateBtn.SetText("Deprecate")
		dv.deprecateBtn.Importance = widget.LowImportance
	}

	dv.titleLabel.SetText(fmt.Sprintf("#%s: %s", task.ID, task.Title))

	// Badges
	dv.badgesRow.Objects = nil
	if task.Deprecated {
		deprecateBadge := MakeBadge("Deprecated", color.NRGBA{R: 220, G: 110, B: 15, A: 255}, theme.Color(theme.ColorNameForeground))
		dv.badgesRow.Add(deprecateBadge)
	}
	tierBadge := MakeBadge(task.Tier.Label(), TierColor(task.Tier), theme.Color(theme.ColorNameForeground))
	sizeBadge := MakeBadge(string(task.Size), SizeColor(task.Size), theme.Color(theme.ColorNameForeground))
	dv.badgesRow.Add(tierBadge)
	dv.badgesRow.Add(sizeBadge)

	if task.ParentID != "" {
		parentBadge := MakeBadge("Parent #"+task.ParentID, color.NRGBA{R: 55, G: 75, B: 105, A: 255}, theme.Color(theme.ColorNameForeground))
		dv.badgesRow.Add(parentBadge)
	}

	if len(task.DependsOn) > 0 {
		for _, id := range task.DependsOn {
			dv.badgesRow.Add(container.NewHBox(widget.NewIcon(DependencyIcon()), MakeBadge("Depends on #"+id, TierColor(model.Tier5), theme.Color(theme.ColorNameForeground))))
		}
	}

	if task.Assignee != "" {
		assignBadge := MakeBadge(FormatAssignee(task.Assignee), AssigneeBadgeColor(), theme.Color(theme.ColorNameForeground))
		dv.badgesRow.Add(assignBadge)
	}

	if task.DueAt != nil {
		if !task.Done && !task.DueAt.After(time.Now()) {
			dueBadge := MakeBadge("⚠️ Overdue: "+task.DueAt.Local().Format("2006-01-02 15:04"), color.NRGBA{R: 200, G: 50, B: 50, A: 255}, theme.Color(theme.ColorNameForeground))
			dv.badgesRow.Add(dueBadge)
		} else {
			dueBadge := MakeBadge("📅 Due: "+task.DueAt.Local().Format("2006-01-02 15:04"), color.NRGBA{R: 45, G: 120, B: 180, A: 255}, theme.Color(theme.ColorNameForeground))
			dv.badgesRow.Add(dueBadge)
		}
	}

	if task.Recurrence != nil {
		recBadge := MakeBadge("🔁 "+recurrenceToOption(task.Recurrence), color.NRGBA{R: 120, G: 60, B: 160, A: 255}, theme.Color(theme.ColorNameForeground))
		dv.badgesRow.Add(recBadge)
	}
	dv.badgesRow.Refresh()

	// Timestamps
	var timeParts []string
	if task.DueAt != nil {
		timeParts = append(timeParts, fmt.Sprintf("Due %s", task.DueAt.Local().Format("2006-01-02 15:04")))
	}
	if task.Recurrence != nil {
		timeParts = append(timeParts, fmt.Sprintf("Repeats %s", recurrenceToOption(task.Recurrence)))
	}
	if !task.InsertedAt.IsZero() {
		timeParts = append(timeParts, fmt.Sprintf("Created %s", task.InsertedAt.Format("2006-01-02 15:04")))
	}
	if !task.UpdatedAt.IsZero() && !task.UpdatedAt.Equal(task.InsertedAt) {
		timeParts = append(timeParts, fmt.Sprintf("Updated %s", task.UpdatedAt.Format("2006-01-02 15:04")))
	}
	if task.TerminatedAt != nil && !task.TerminatedAt.IsZero() {
		timeParts = append(timeParts, fmt.Sprintf("Completed %s", task.TerminatedAt.Format("2006-01-02 15:04")))
	}
	dv.timeLabel.SetText(strings.Join(timeParts, "   ·   "))

	// Description
	dv.descContent.Objects = nil
	descTrimmed := strings.TrimSpace(task.Description)
	if descTrimmed != "" {
		dv.descContent.Add(RenderMarkdown(descTrimmed))
	} else {
		dv.descContent.Add(widget.NewLabelWithStyle("(No description provided)", fyne.TextAlignLeading, fyne.TextStyle{}))
	}
	dv.descContent.Refresh()

	// Resolution
	resTrimmed := strings.TrimSpace(task.Resolution)
	if resTrimmed != "" {
		dv.resContent.Objects = nil
		dv.resContent.Add(RenderMarkdown(resTrimmed))
		dv.resBox.Show()
	} else {
		dv.resBox.Hide()
	}
	dv.resContent.Refresh()

	dv.Container.Refresh()
}
