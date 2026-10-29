package store_test

import (
	"os"
	"testing"
	"time"

	"github.com/altenwald/backlog/pkg/model"
)

func TestTaskRecurrenceAndScheduling(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	slug := "recurring-test"
	if _, err := st.CreateProject(slug, "Recurring Test", "Testing recurring tasks"); err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	dueAt := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	rule := &model.RecurrenceRule{
		Cadence:  model.CadenceDaily,
		Interval: 2,
		MaxCount: 3,
	}

	// 1. Add a recurring task
	created, err := st.AddTask(slug, model.Task{
		Title:      "Daily standup prep",
		Size:       model.SizeS,
		Tier:       model.Tier2,
		Assignee:   "manuel",
		DueAt:      &dueAt,
		Recurrence: rule,
	})
	if err != nil {
		t.Fatalf("AddTask failed: %v", err)
	}
	if created.DueAt == nil || !created.DueAt.Equal(dueAt) {
		t.Fatalf("expected DueAt %v, got %v", dueAt, created.DueAt)
	}
	if created.Recurrence == nil || created.Recurrence.Cadence != model.CadenceDaily {
		t.Fatalf("expected daily recurrence, got %+v", created.Recurrence)
	}
	if created.RecurrenceID == "" {
		t.Fatal("expected RecurrenceID to be auto-generated")
	}
	recID := created.RecurrenceID

	// 2. Query and filter by DueBefore, DueAfter, HasRecurrence
	hasRec := true
	tasksWithRec, err := st.ListTasks(slug, model.TaskFilter{HasRecurrence: &hasRec})
	if err != nil || len(tasksWithRec) != 1 {
		t.Fatalf("expected 1 recurring task, got %d (err: %v)", len(tasksWithRec), err)
	}

	noRec := false
	tasksWithoutRec, err := st.ListTasks(slug, model.TaskFilter{HasRecurrence: &noRec})
	if err != nil || len(tasksWithoutRec) != 0 {
		t.Fatalf("expected 0 non-recurring tasks, got %d (err: %v)", len(tasksWithoutRec), err)
	}

	before := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	tasksDueBefore, err := st.ListTasks(slug, model.TaskFilter{DueBefore: &before})
	if err != nil || len(tasksDueBefore) != 1 {
		t.Fatalf("expected 1 task due before Oct 2, got %d (err: %v)", len(tasksDueBefore), err)
	}

	after := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	tasksDueAfter, err := st.ListTasks(slug, model.TaskFilter{DueAfter: &after})
	if err != nil || len(tasksDueAfter) != 0 {
		t.Fatalf("expected 0 tasks due after Oct 2, got %d (err: %v)", len(tasksDueAfter), err)
	}

	// 3. Complete the task #1 -> should spawn task #2
	completed, err := st.CompleteTask(slug, created.ID, true, "Done standup")
	if err != nil {
		t.Fatalf("CompleteTask failed: %v", err)
	}
	if !completed.Done || completed.TerminatedAt == nil {
		t.Fatal("expected task to be marked done with terminated_at")
	}

	allTasks, err := st.ListTasks(slug, model.TaskFilter{})
	if err != nil {
		t.Fatalf("ListTasks failed: %v", err)
	}
	if len(allTasks) != 2 {
		t.Fatalf("expected 2 tasks (1 completed + 1 spawned), got %d", len(allTasks))
	}

	// Verify spawned task
	var spawned model.Task
	for _, tk := range allTasks {
		if tk.ID != created.ID {
			spawned = tk
			break
		}
	}
	if spawned.ID == "" || spawned.Done {
		t.Fatalf("expected open spawned task, got %+v", spawned)
	}
	if spawned.RecurrenceID != recID {
		t.Fatalf("expected matching RecurrenceID %q, got %q", recID, spawned.RecurrenceID)
	}
	if spawned.Recurrence == nil || spawned.Recurrence.Count != 1 {
		t.Fatalf("expected spawned recurrence count 1, got %+v", spawned.Recurrence)
	}
	if spawned.Title != "Daily standup prep" || spawned.Assignee != "manuel" {
		t.Fatalf("expected preserved title and assignee, got %+v", spawned)
	}

	// 4. Test MaxCount exhaustion
	// Task #2 (count=1), complete it -> spawns Task #3 (count=2)
	_, err = st.CompleteTask(slug, spawned.ID, true)
	if err != nil {
		t.Fatalf("CompleteTask #2 failed: %v", err)
	}

	tasksRound3, err := st.ListTasks(slug, model.TaskFilter{Done: boolPtr(false)})
	if err != nil || len(tasksRound3) != 1 {
		t.Fatalf("expected 1 open task (#3), got %d", len(tasksRound3))
	}
	task3 := tasksRound3[0]
	if task3.Recurrence.Count != 2 {
		t.Fatalf("expected task #3 count=2, got %d", task3.Recurrence.Count)
	}

	// Complete Task #3 (count=2, max_count=3) -> count becomes 3 (reached max), so NO Task #4 is spawned
	_, err = st.CompleteTask(slug, task3.ID, true)
	if err != nil {
		t.Fatalf("CompleteTask #3 failed: %v", err)
	}

	tasksRound4, err := st.ListTasks(slug, model.TaskFilter{Done: boolPtr(false)})
	if err != nil || len(tasksRound4) != 0 {
		t.Fatalf("expected 0 open tasks after reaching max_count, got %d", len(tasksRound4))
	}
}

func TestUpdateTaskRecurrenceAndClear(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	slug := "upd-recurrence-test"
	if _, err := st.CreateProject(slug, "Upd Recurrence", ""); err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// Create normal task
	created, err := st.AddTask(slug, model.Task{Title: "One-off task"})
	if err != nil {
		t.Fatalf("AddTask failed: %v", err)
	}

	// Update to add DueAt and Recurrence
	due := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	rule := &model.RecurrenceRule{
		Cadence:  model.CadenceWeekly,
		Interval: 1,
	}
	updated, err := st.UpdateTask(slug, model.TaskUpdate{
		ID:         created.ID,
		DueAt:      &due,
		Recurrence: rule,
	})
	if err != nil {
		t.Fatalf("UpdateTask failed: %v", err)
	}
	if updated.DueAt == nil || !updated.DueAt.Equal(due) {
		t.Fatalf("expected DueAt %v, got %v", due, updated.DueAt)
	}
	if updated.Recurrence == nil || updated.Recurrence.Cadence != model.CadenceWeekly {
		t.Fatalf("expected weekly recurrence, got %+v", updated.Recurrence)
	}
	if updated.RecurrenceID == "" {
		t.Fatal("expected RecurrenceID to be populated")
	}

	// Update with ClearRecurrence and ClearDueAt
	cleared, err := st.UpdateTask(slug, model.TaskUpdate{
		ID:              created.ID,
		ClearDueAt:      true,
		ClearRecurrence: true,
	})
	if err != nil {
		t.Fatalf("UpdateTask clear failed: %v", err)
	}
	if cleared.DueAt != nil {
		t.Fatalf("expected nil DueAt, got %v", cleared.DueAt)
	}
	if cleared.Recurrence != nil || cleared.RecurrenceID != "" {
		t.Fatalf("expected cleared recurrence, got %+v (id=%q)", cleared.Recurrence, cleared.RecurrenceID)
	}
}

func boolPtr(b bool) *bool {
	return &b
}
