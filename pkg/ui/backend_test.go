//go:build darwin || linux || windows

package ui

import (
	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/store"
	"testing"
	"time"
)

func TestLiveBackendUsesStoredTasksAndSpecification(t *testing.T) {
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
	due := time.Now().Add(-time.Hour)
	parent, err := st.AddTask("live", model.Task{Title: "Parent", Tier: model.Tier1, Size: model.SizeL})
	if err != nil {
		t.Fatal(err)
	}
	child, err := st.AddTask("live", model.Task{Title: "Child", Tier: model.Tier2, Size: model.SizeS, DependsOn: []string{parent.ID}, DueAt: &due})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.UpdateSpecSection("live", "main", ptr("Real specification"), ptr("# Real project\n\nNo sample data."))
	if err != nil {
		t.Fatal(err)
	}
	b := NewBacklogApp(st)
	if len(b.tasks) != 2 || b.tasks[1].raw.ID != child.ID || b.parentOf(1) != 0 {
		t.Fatalf("incorrect live outline: %+v", b.tasks)
	}
	if !isOverdue(b.tasks[1]) {
		t.Fatal("due date ignored")
	}
	if len(b.sections) != 1 || b.sections[0].Body != "# Real project\n\nNo sample data." {
		t.Fatalf("incorrect spec: %+v", b.sections)
	}
	b.selectedID = child.ID
	b.refreshData()
	if b.selected != 1 {
		t.Fatal("selection was lost")
	}
	b.setTaskDone(0, true)
	tasks, _ := st.ListTasks("live", model.TaskFilter{})
	if !tasks[0].Done {
		t.Fatal("completion was not persisted")
	}
	// A stale GUI snapshot must not overwrite an edit made through another client.
	old := b.tasks[1].raw
	_, err = st.UpdateTask("live", model.TaskUpdate{ID: old.ID, Title: "Updated elsewhere"})
	if err != nil {
		t.Fatal(err)
	}
	b.setTaskDone(1, true)
	if b.status == "" {
		t.Fatal("stale completion must report conflict")
	}
	tasks, _ = st.ListTasks("live", model.TaskFilter{})
	for _, task := range tasks {
		if task.ID == child.ID && task.Done {
			t.Fatal("stale task completed")
		}
	}
}
func TestEmptyBackendAndFutureDueDate(t *testing.T) {
	st, err := store.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	b := NewBacklogApp(st)
	if b.selected != -1 || len(b.tasks) != 0 {
		t.Fatal("empty app contains sample tasks")
	}
	future := time.Now().Add(time.Hour)
	if isOverdue(task{raw: model.Task{DueAt: &future}, due: "future"}) {
		t.Fatal("future task shown overdue")
	}
}
func TestMultilineReplacementPreservesUnicodeAndNewlines(t *testing.T) {
	var saved string
	w := newMultiline("first\n🚀 last", nil, func(s string) { saved = s })
	w.anchor = 6
	w.cursor = 7
	w.replace("**second**\n")
	if saved != "first\n**second**\n last" {
		t.Fatalf("incorrect edit: %q", saved)
	}
}

func ptr(s string) *string { return &s }
