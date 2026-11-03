package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/scheduler"
	"github.com/altenwald/backlog/pkg/store"
)

func TestTrayMenuOverdueSubmenu(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("Test")
	tmpDir, err := os.MkdirTemp("", "backlog-tray-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	st, err := store.NewStore(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_, err = st.CreateProject("testproj", "Test Project", "")
	if err != nil {
		t.Fatal(err)
	}

	tm := &TrayManager{
		app:    a,
		window: w,
		store:  st,
	}

	// 1. Without overdue tasks
	menuNoOverdue := tm.buildMenu("testproj", nil)
	for _, item := range menuNoOverdue.Items {
		if strings.Contains(item.Label, "Due Tasks") {
			t.Fatalf("expected no Due Tasks item when overdue is empty, got: %s", item.Label)
		}
	}

	// 2. With overdue tasks
	now := time.Now()
	overdueTasks := []scheduler.OverdueTask{
		{
			ProjectSlug: "testproj",
			ProjectName: "Test Project",
			Task: model.Task{
				ID:    "1",
				Title: "Fix critical bug",
				DueAt: &now,
			},
		},
		{
			ProjectSlug: "testproj",
			ProjectName: "Test Project",
			Task: model.Task{
				ID:    "2",
				Title: "Update docs",
				DueAt: &now,
			},
		},
	}

	menuWithOverdue := tm.buildMenu("testproj", overdueTasks)
	var dueSubmenuItem *fyne.MenuItem
	for _, item := range menuWithOverdue.Items {
		if strings.Contains(item.Label, "Due Tasks") {
			dueSubmenuItem = item
			break
		}
	}

	if dueSubmenuItem == nil {
		t.Fatal("expected Due Tasks submenu item to exist")
	}
	if dueSubmenuItem.ChildMenu == nil {
		t.Fatal("expected Due Tasks item to have a ChildMenu (submenu)")
	}
	if len(dueSubmenuItem.ChildMenu.Items) != 2 {
		t.Fatalf("expected 2 items in Due Tasks submenu, got %d", len(dueSubmenuItem.ChildMenu.Items))
	}
	if dueSubmenuItem.ChildMenu.Items[0].Label != "[Test Project] #1: Fix critical bug" {
		t.Fatalf("unexpected child item label: %q", dueSubmenuItem.ChildMenu.Items[0].Label)
	}
	if dueSubmenuItem.ChildMenu.Items[1].Label != "[Test Project] #2: Update docs" {
		t.Fatalf("unexpected child item label: %q", dueSubmenuItem.ChildMenu.Items[1].Label)
	}
}
