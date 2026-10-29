package scheduler_test

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/scheduler"
	"github.com/altenwald/backlog/pkg/store"
)

type mockNotifier struct {
	mu            sync.Mutex
	notifications []string // list of task IDs
}

func (m *mockNotifier) NotifyHuman(projectSlug, projectName string, task model.Task) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notifications = append(m.notifications, task.ID)
	return nil
}

func (m *mockNotifier) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.notifications)
}

func setupTestStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	tmpDir, err := os.MkdirTemp("", "backlog-sched-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	st, err := store.NewStore(tmpDir)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		t.Fatalf("failed to initialize store: %v", err)
	}

	return st, tmpDir
}

func TestSchedulerDueDetectionAndNotification(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	slug := "sched-test"
	if _, err := st.CreateProject(slug, "Sched Test", ""); err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	now := time.Now()
	pastDue := now.Add(-5 * time.Minute)
	futureDue := now.Add(10 * time.Minute)

	// Task 1: Overdue, assigned to human (manuel) -> should be overdue and notified
	t1, err := st.AddTask(slug, model.Task{
		Title:    "Human Overdue Task",
		Assignee: "manuel",
		DueAt:    &pastDue,
	})
	if err != nil {
		t.Fatalf("AddTask 1 failed: %v", err)
	}

	// Task 2: Overdue, assigned to AI (claude) -> should be overdue, but NOT notified on human channel
	_, err = st.AddTask(slug, model.Task{
		Title:    "AI Overdue Task",
		Assignee: "claude",
		DueAt:    &pastDue,
	})
	if err != nil {
		t.Fatalf("AddTask 2 failed: %v", err)
	}

	// Task 3: Future due -> not overdue
	_, err = st.AddTask(slug, model.Task{
		Title:    "Future Task",
		Assignee: "manuel",
		DueAt:    &futureDue,
	})
	if err != nil {
		t.Fatalf("AddTask 3 failed: %v", err)
	}

	mockNotif := &mockNotifier{}
	var changeCount int
	sched := scheduler.New(st, mockNotif,
		scheduler.WithPollInterval(100*time.Millisecond),
		scheduler.WithRenotifyTimeout(1*time.Hour),
		scheduler.WithOnOverdueChange(func(tasks []scheduler.OverdueTask) {
			changeCount = len(tasks)
		}),
	)

	// Check due tasks
	overdue := sched.CheckDueTasks(now)
	if len(overdue) != 2 {
		t.Fatalf("expected 2 overdue tasks, got %d", len(overdue))
	}
	if changeCount != 2 {
		t.Fatalf("expected OnOverdueChange with 2 tasks, got %d", changeCount)
	}

	// Only human task should have notified
	if mockNotif.count() != 1 {
		t.Fatalf("expected exactly 1 human notification, got %d", mockNotif.count())
	}

	// Checking again immediately should not re-notify (deduplication)
	sched.CheckDueTasks(now)
	if mockNotif.count() != 1 {
		t.Fatalf("expected still 1 notification after immediate re-check, got %d", mockNotif.count())
	}

	// Snoozing task #1 for 10 minutes
	sched.Snooze(slug, t1.ID, 10*time.Minute)

	// Checking with now+30s -> still snoozed, no notification
	sched.CheckDueTasks(now.Add(30 * time.Second))
	if mockNotif.count() != 1 {
		t.Fatalf("expected still 1 notification while snoozed, got %d", mockNotif.count())
	}

	// Completing task #1
	_, err = st.CompleteTask(slug, t1.ID, true)
	if err != nil {
		t.Fatalf("CompleteTask failed: %v", err)
	}

	// Recheck -> only 1 overdue task remains (Task #2)
	overdueAfterComplete := sched.CheckDueTasks(now)
	if len(overdueAfterComplete) != 1 {
		t.Fatalf("expected 1 overdue task after completing task 1, got %d", len(overdueAfterComplete))
	}
}

func TestSchedulerLifecycle(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	slug := "sched-life"
	if _, err := st.CreateProject(slug, "Life Test", ""); err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	mockNotif := &mockNotifier{}
	sched := scheduler.New(st, mockNotif,
		scheduler.WithPollInterval(50*time.Millisecond),
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go sched.Start(ctx)

	// Add an overdue task while scheduler is running
	pastDue := time.Now().Add(-1 * time.Minute)
	_, err := st.AddTask(slug, model.Task{
		Title:    "Dynamic Due Task",
		Assignee: "manuel",
		DueAt:    &pastDue,
	})
	if err != nil {
		t.Fatalf("AddTask failed: %v", err)
	}

	// Wait briefly for reactive event + poll
	var notified bool
	for i := 0; i < 20; i++ {
		time.Sleep(50 * time.Millisecond)
		if mockNotif.count() > 0 && sched.OverdueCount() > 0 {
			notified = true
			break
		}
	}

	if !notified {
		t.Fatalf("expected scheduler to detect and notify dynamically added task, count=%d, overdue=%d",
			mockNotif.count(), sched.OverdueCount())
	}
}
