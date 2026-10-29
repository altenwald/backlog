package ui

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"github.com/altenwald/backlog/pkg/model"
)

// List rows are recycled: status, icons and callback targets must follow the
// newly bound task, without triggering completion while scrolling or filtering.
func TestTaskRowRebind(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	var toggledID string
	row := NewTaskRowItem(func(id string, done bool) { toggledID = id })
	row.bindPlacement(model.Task{ID: "84", Title: "Dependent task", DependsOn: []string{"80"}, Deprecated: true, Done: true, Assignee: "claude", Size: model.SizeM, Tier: model.Tier2}, taskPlacement{Depth: 2, AnchorID: "80"})
	if !row.branch.Visible() || !row.indent.Visible() || !row.dependency.Visible() || !strings.Contains(row.metadata.Text, "Depends on #80") {
		t.Fatal("dependency missing")
	}
	row.Bind(model.Task{ID: "90", Title: "Independent task", Size: model.SizeS, Tier: model.Tier3})
	if row.branch.Visible() || row.indent.Visible() || row.dependency.Visible() || row.check.Checked || strings.Contains(row.metadata.Text, "claude") || strings.Contains(row.metadata.Text, "Deprecated") {
		t.Fatal("recycled row retained old task state")
	}
	if toggledID != "" {
		t.Fatal("binding a row must not complete a task")
	}
	test.Tap(row.check)
	if toggledID != "90" {
		t.Fatalf("completion targeted %q, want 90", toggledID)
	}
}

func TestFilterCountsIncludeCompleted(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	fb := NewFilterBar(nil)
	fb.UpdateCounts(&model.Summary{OpenTasks: 2, TotalTasks: 5, TierCounts: map[model.Tier]int{model.Tier1: 1}, TotalTierCounts: map[model.Tier]int{model.Tier1: 3}})
	if fb.buttons[0].Text != "All (2)" {
		t.Fatal("open count missing")
	}
	test.Tap(fb.hideDoneCheck)
	if fb.buttons[0].Text != "All (5)" || fb.buttons[1].Text != "T1 (3)" {
		t.Fatal("counts must include completed tasks when visible")
	}
	test.Tap(fb.hideDoneCheck)
	if fb.buttons[0].Text != "All (2)" || fb.buttons[1].Text != "T1 (1)" {
		t.Fatal("counts must return to open tasks")
	}
}

func TestTaskRowItemScheduledAndRecurring(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	row := NewTaskRowItem(nil)

	// Past due (overdue)
	past := time.Now().Add(-2 * time.Hour)
	rec := &model.RecurrenceRule{Cadence: model.CadenceDaily, Interval: 1}
	task1 := model.Task{
		ID:         "1",
		Title:      "Overdue Task",
		Size:       model.SizeM,
		Tier:       model.Tier1,
		DueAt:      &past,
		Recurrence: rec,
	}
	row.Bind(task1)

	if !strings.Contains(row.metadata.Text, "⚠️ Overdue:") {
		t.Fatalf("expected overdue badge in metadata: %s", row.metadata.Text)
	}
	if !strings.Contains(row.metadata.Text, "🔁 Daily") {
		t.Fatalf("expected recurrence badge in metadata: %s", row.metadata.Text)
	}

	// Future due
	future := time.Now().Add(24 * time.Hour)
	task2 := model.Task{
		ID:    "2",
		Title: "Future Task",
		Size:  model.SizeS,
		Tier:  model.Tier2,
		DueAt: &future,
	}
	row.Bind(task2)

	if !strings.Contains(row.metadata.Text, "📅 Due:") {
		t.Fatalf("expected due badge in metadata: %s", row.metadata.Text)
	}
	if strings.Contains(row.metadata.Text, "⚠️ Overdue:") {
		t.Fatalf("unexpected overdue badge for future task: %s", row.metadata.Text)
	}
}

func TestFilterBarOverdueToggle(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	var emitted model.TaskFilter
	fb := NewFilterBar(func(f model.TaskFilter) {
		emitted = f
	})

	if emitted.DueBefore != nil {
		t.Fatal("expected nil DueBefore initially")
	}

	// Toggle Overdue
	test.Tap(fb.overdueCheck)
	if emitted.DueBefore == nil {
		t.Fatal("expected DueBefore to be set after tapping overdue check")
	}

	// Untoggle Overdue
	test.Tap(fb.overdueCheck)
	if emitted.DueBefore != nil {
		t.Fatal("expected nil DueBefore after untoggling overdue check")
	}
}

func TestRecurrenceUIHelpers(t *testing.T) {
	dailyRule := optionToRecurrence("Daily")
	if dailyRule == nil || dailyRule.Cadence != model.CadenceDaily {
		t.Fatalf("optionToRecurrence(Daily) failed: %+v", dailyRule)
	}
	if recurrenceToOption(dailyRule) != "Daily" {
		t.Fatalf("recurrenceToOption failed: %s", recurrenceToOption(dailyRule))
	}

	wdRule := optionToRecurrence("Daily (Weekdays only)")
	if wdRule == nil || !wdRule.WeekdaysOnly {
		t.Fatalf("optionToRecurrence(Daily (Weekdays only)) failed: %+v", wdRule)
	}
	if recurrenceToOption(wdRule) != "Daily (Weekdays only)" {
		t.Fatalf("recurrenceToOption failed: %s", recurrenceToOption(wdRule))
	}

	afterRule := optionToRecurrence("After completion (+3 days)")
	if afterRule == nil || afterRule.Cadence != model.CadenceAfterCompletion || afterRule.Interval != 3 {
		t.Fatalf("optionToRecurrence(After completion (+3 days)) failed: %+v", afterRule)
	}
	if recurrenceToOption(afterRule) != "After completion (+3 days)" {
		t.Fatalf("recurrenceToOption failed: %s", recurrenceToOption(afterRule))
	}

	// Test parseUIDueAt
	parsed := parseUIDueAt("2026-10-30 09:00")
	if parsed == nil {
		t.Fatal("expected parsed non-nil time")
	}
	if parsed.Year() != 2026 || parsed.Month() != 10 || parsed.Day() != 30 {
		t.Fatalf("unexpected parsed date: %v", parsed)
	}

	// Test empty or invalid
	if parseUIDueAt("") != nil {
		t.Fatal("expected nil for empty date")
	}
	if parseUIDueAt("invalid-date") != nil {
		t.Fatal("expected nil for invalid date")
	}
}
