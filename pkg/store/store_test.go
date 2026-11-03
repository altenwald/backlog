package store_test

import (
	"os"
	"testing"
	"time"

	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/store"
)

func setupTestStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	tmpDir, err := os.MkdirTemp("", "backlog-store-test-*")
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

func TestTaskHierarchyAndCascadeDelete(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	projSlug := "hierarchy-test"
	_, err := st.CreateProject(projSlug, "Hierarchy Test", "Testing task tree")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// 1. Create root task #1
	root, err := st.AddTask(projSlug, model.Task{
		Title: "Root Feature 1",
		Size:  model.SizeXL,
		Tier:  model.Tier1,
	})
	if err != nil {
		t.Fatalf("AddTask root failed: %v", err)
	}
	if root.ID != "1" {
		t.Fatalf("expected root ID '1', got '%s'", root.ID)
	}

	// 2. Fail when parent doesn't exist
	_, err = st.AddTask(projSlug, model.Task{
		Title:    "Invalid Child",
		ParentID: "999",
	})
	if err == nil {
		t.Fatal("expected error when adding task with non-existent parent, got nil")
	}

	// 3. Create child task #2 under #1
	child, err := st.AddTask(projSlug, model.Task{
		Title:    "Child Task 2",
		ParentID: root.ID,
		Size:     model.SizeM,
		Tier:     model.Tier2,
	})
	if err != nil {
		t.Fatalf("AddTask child failed: %v", err)
	}

	// 4. Create grandchild task #3 under #2
	grandchild, err := st.AddTask(projSlug, model.Task{
		Title:    "Grandchild Task 3",
		ParentID: child.ID,
		Size:     model.SizeS,
		Tier:     model.Tier3,
	})
	if err != nil {
		t.Fatalf("AddTask grandchild failed: %v", err)
	}

	// 5. Create independent root task #4
	root2, err := st.AddTask(projSlug, model.Task{
		Title: "Independent Root 4",
		Size:  model.SizeM,
		Tier:  model.Tier2,
	})
	if err != nil {
		t.Fatalf("AddTask root2 failed: %v", err)
	}

	// 6. Test cycle detection on update: try to set root's parent to grandchild
	_, err = st.UpdateTask(projSlug, model.TaskUpdate{
		ID:       root.ID,
		ParentID: grandchild.ID,
	})
	if err == nil {
		t.Fatal("expected circular dependency error, got nil")
	}

	// 7. Test self-parenting prevention
	_, err = st.UpdateTask(projSlug, model.TaskUpdate{
		ID:       root.ID,
		ParentID: root.ID,
	})
	if err == nil {
		t.Fatal("expected self-parenting error, got nil")
	}

	// 8. Test ListTasks filtering by ParentID
	emptyParent := ""
	rootTasks, err := st.ListTasks(projSlug, model.TaskFilter{ParentID: &emptyParent})
	if err != nil {
		t.Fatalf("ListTasks root failed: %v", err)
	}
	if len(rootTasks) != 2 {
		t.Fatalf("expected 2 root tasks, got %d", len(rootTasks))
	}

	parent1 := root.ID
	childTasks, err := st.ListTasks(projSlug, model.TaskFilter{ParentID: &parent1})
	if err != nil {
		t.Fatalf("ListTasks child failed: %v", err)
	}
	if len(childTasks) != 1 || childTasks[0].ID != child.ID {
		t.Fatalf("expected child task %s, got %+v", child.ID, childTasks)
	}

	// 9. Test cascade deletion: deleting root task #1 must delete #1, #2, and #3
	err = st.DeleteTask(projSlug, root.ID)
	if err != nil {
		t.Fatalf("DeleteTask root failed: %v", err)
	}

	remaining, err := st.ListTasks(projSlug, model.TaskFilter{})
	if err != nil {
		t.Fatalf("ListTasks remaining failed: %v", err)
	}
	if len(remaining) != 1 || remaining[0].ID != root2.ID {
		t.Fatalf("expected only root2 (%s) remaining after cascade delete, got %d tasks: %+v", root2.ID, len(remaining), remaining)
	}

	// Ensure persistence survives reload
	stReloaded, err := store.NewStore(tmpDir)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	reloadedTasks, err := stReloaded.ListTasks(projSlug, model.TaskFilter{})
	if err != nil || len(reloadedTasks) != 1 {
		t.Fatalf("expected 1 task after reload, got %d (err %v)", len(reloadedTasks), err)
	}
}

func TestTaskDependenciesAndBlocking(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	projSlug := "dep-test"
	_, err := st.CreateProject(projSlug, "Dependencies Test", "Testing blocked by and dependencies")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// 1. Create task #1 (Prerequisite)
	t1, err := st.AddTask(projSlug, model.Task{
		Title: "Database schema migration",
		Size:  model.SizeM,
		Tier:  model.Tier2,
	})
	if err != nil {
		t.Fatalf("AddTask t1 failed: %v", err)
	}

	// 2. Create task #2 depending on #1
	t2, err := st.AddTask(projSlug, model.Task{
		Title:     "Write data ingestion script",
		DependsOn: []string{t1.ID},
		Size:      model.SizeL,
		Tier:      model.Tier1, // Higher tier, but blocked!
	})
	if err != nil {
		t.Fatalf("AddTask t2 failed: %v", err)
	}

	// 3. Create task #3 independent
	t3, err := st.AddTask(projSlug, model.Task{
		Title: "Setup CI linter",
		Size:  model.SizeS,
		Tier:  model.Tier2,
	})
	if err != nil {
		t.Fatalf("AddTask t3 failed: %v", err)
	}

	// 4. Verify blocked state in ListTasks
	trueVal := true
	falseVal := false
	blockedTasks, err := st.ListTasks(projSlug, model.TaskFilter{Blocked: &trueVal})
	if err != nil {
		t.Fatalf("ListTasks blocked failed: %v", err)
	}
	if len(blockedTasks) != 1 || blockedTasks[0].ID != t2.ID {
		t.Fatalf("expected t2 (%s) to be blocked, got %+v", t2.ID, blockedTasks)
	}

	unblockedTasks, err := st.ListTasks(projSlug, model.TaskFilter{Blocked: &falseVal})
	if err != nil {
		t.Fatalf("ListTasks unblocked failed: %v", err)
	}
	if len(unblockedTasks) != 2 {
		t.Fatalf("expected 2 unblocked tasks, got %d", len(unblockedTasks))
	}

	// 5. Test GetTopPriorities: even though t2 is Tier 1, it's blocked, so unblocked tasks (t1 or t3) should come first!
	top, err := st.GetTopPriorities(projSlug, 5)
	if err != nil {
		t.Fatalf("GetTopPriorities failed: %v", err)
	}
	if top[0].ID == t2.ID {
		t.Fatalf("blocked task t2 should not be the top priority before unblocked tasks")
	}

	// 6. Test circular dependency prevention in UpdateTask
	_, err = st.UpdateTask(projSlug, model.TaskUpdate{
		ID:        t1.ID,
		DependsOn: []string{t2.ID}, // t2 depends on t1, t1 depends on t2 -> circular!
	})
	if err == nil {
		t.Fatal("expected error on circular dependency, got nil")
	}

	// 7. Complete task #1 -> task #2 should now be unblocked!
	_, err = st.CompleteTask(projSlug, t1.ID, true)
	if err != nil {
		t.Fatalf("CompleteTask failed: %v", err)
	}

	blockedAfterDone, err := st.ListTasks(projSlug, model.TaskFilter{Blocked: &trueVal})
	if err != nil {
		t.Fatalf("ListTasks blocked failed: %v", err)
	}
	if len(blockedAfterDone) != 0 {
		t.Fatalf("expected 0 blocked tasks after t1 completed, got %d", len(blockedAfterDone))
	}

	// 8. Test delete cleanup: add task #4 depending on #3, then delete #3
	t4, err := st.AddTask(projSlug, model.Task{
		Title:     "Run CI linter in workflow",
		DependsOn: []string{t3.ID},
	})
	if err != nil {
		t.Fatalf("AddTask t4 failed: %v", err)
	}

	err = st.DeleteTask(projSlug, t3.ID)
	if err != nil {
		t.Fatalf("DeleteTask t3 failed: %v", err)
	}

	t4Reloaded, err := st.ListTasks(projSlug, model.TaskFilter{})
	if err != nil {
		t.Fatalf("ListTasks failed: %v", err)
	}
	for _, task := range t4Reloaded {
		if task.ID == t4.ID {
			if len(task.DependsOn) != 0 {
				t.Fatalf("expected depends_on to be cleaned up after deleting t3, got %+v", task.DependsOn)
			}
		}
	}
}

func TestProjectLifecycleAndSummary(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	// 1. Initially no projects exist in fresh store
	projs := st.ListProjects()
	if len(projs) != 0 {
		t.Fatalf("expected 0 default projects, got %d", len(projs))
	}

	// 2. Create new project
	p1, err := st.CreateProject("mobile-app", "Mobile App", "iOS and Android client")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}
	if p1.Slug != "mobile-app" {
		t.Fatalf("expected slug 'mobile-app', got '%s'", p1.Slug)
	}

	// 3. Set active project
	err = st.SetActiveProject("mobile-app")
	if err != nil {
		t.Fatalf("SetActiveProject failed: %v", err)
	}
	if st.GetActiveProjectSlug() != "mobile-app" {
		t.Fatalf("expected active project 'mobile-app', got '%s'", st.GetActiveProjectSlug())
	}

	// 4. Add tasks and test Summary
	_, _ = st.AddTask("mobile-app", model.Task{Title: "Task 1", Size: model.SizeS, Tier: model.Tier1})
	t2, _ := st.AddTask("mobile-app", model.Task{Title: "Task 2", Size: model.SizeM, Tier: model.Tier2})
	_, _ = st.AddTask("mobile-app", model.Task{Title: "Task 3", Size: model.SizeL, Tier: model.Tier3})

	// Mark t2 as done
	_, err = st.CompleteTask("mobile-app", t2.ID, true)
	if err != nil {
		t.Fatalf("CompleteTask failed: %v", err)
	}

	summary, err := st.GetSummary("mobile-app")
	if err != nil {
		t.Fatalf("GetSummary failed: %v", err)
	}
	if summary.TotalTasks != 3 {
		t.Fatalf("expected 3 total tasks, got %d", summary.TotalTasks)
	}
	if summary.OpenTasks != 2 {
		t.Fatalf("expected 2 open tasks, got %d", summary.OpenTasks)
	}
	if summary.CompletedTasks != 1 {
		t.Fatalf("expected 1 completed task, got %d", summary.CompletedTasks)
	}
	if summary.OpenSizeCounts[model.SizeS] != 1 || summary.OpenSizeCounts[model.SizeL] != 1 {
		t.Fatalf("unexpected OpenSizeCounts: %+v", summary.OpenSizeCounts)
	}

	// 5. Test GetProject
	pLoaded, err := st.GetProject("mobile-app")
	if err != nil {
		t.Fatalf("GetProject failed: %v", err)
	}
	if len(pLoaded.Tasks) != 3 {
		t.Fatalf("expected 3 tasks in project, got %d", len(pLoaded.Tasks))
	}

	// 6. Delete project
	err = st.DeleteProject("mobile-app")
	if err != nil {
		t.Fatalf("DeleteProject failed: %v", err)
	}

	// After deletion, active project must fallback to remaining project
	if st.GetActiveProjectSlug() == "mobile-app" {
		t.Fatalf("expected active project to change after deleting mobile-app")
	}
}

func TestTaskFilteringAndAssignment(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	projSlug := "filter-test"
	_, _ = st.CreateProject(projSlug, "Filter Test", "Testing filters")

	t1, _ := st.AddTask(projSlug, model.Task{
		Title:    "Frontend Refactor",
		Size:     model.SizeM,
		Tier:     model.Tier3,
		Assignee: "alice",
	})
	t2, _ := st.AddTask(projSlug, model.Task{
		Title:    "Backend API performance optimization",
		Size:     model.SizeXL,
		Tier:     model.Tier1,
		Assignee: "bob",
	})
	t3, _ := st.AddTask(projSlug, model.Task{
		Title: "Documentation update",
		Size:  model.SizeXS,
		Tier:  model.Tier4,
	})

	// Test AssignTask
	updated, err := st.AssignTask(projSlug, t3.ID, "charlie")
	if err != nil {
		t.Fatalf("AssignTask failed: %v", err)
	}
	if updated.Assignee != "charlie" {
		t.Fatalf("expected assignee 'charlie', got '%s'", updated.Assignee)
	}

	// Filter by Assignee "alice"
	alice := "alice"
	tasksAlice, _ := st.ListTasks(projSlug, model.TaskFilter{Assignee: &alice})
	if len(tasksAlice) != 1 || tasksAlice[0].ID != t1.ID {
		t.Fatalf("expected t1 for assignee alice, got %+v", tasksAlice)
	}

	// Filter by Assignee "unassigned" after unassigning t1
	_, _ = st.AssignTask(projSlug, t1.ID, "")
	unassigned := "unassigned"
	tasksUnassigned, _ := st.ListTasks(projSlug, model.TaskFilter{Assignee: &unassigned})
	if len(tasksUnassigned) != 1 || tasksUnassigned[0].ID != t1.ID {
		t.Fatalf("expected t1 for unassigned filter, got %+v", tasksUnassigned)
	}

	// Filter by Search
	searchRes, _ := st.ListTasks(projSlug, model.TaskFilter{Search: "performance"})
	if len(searchRes) != 1 || searchRes[0].ID != t2.ID {
		t.Fatalf("expected t2 for search 'performance', got %+v", searchRes)
	}

	// Filter by Size
	szXL := model.SizeXL
	tasksXL, _ := st.ListTasks(projSlug, model.TaskFilter{Size: &szXL})
	if len(tasksXL) != 1 || tasksXL[0].ID != t2.ID {
		t.Fatalf("expected t2 for size XL, got %+v", tasksXL)
	}

	// Filter by Tier
	tier1 := model.Tier1
	tasksT1, _ := st.ListTasks(projSlug, model.TaskFilter{Tier: &tier1})
	if len(tasksT1) != 1 || tasksT1[0].ID != t2.ID {
		t.Fatalf("expected t2 for tier 1, got %+v", tasksT1)
	}
}

func TestStoreEvents(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	ch := st.Subscribe()

	projSlug := "event-test"
	_, _ = st.CreateProject(projSlug, "Events Test", "")

	task, err := st.AddTask(projSlug, model.Task{Title: "Notify task"})
	if err != nil {
		t.Fatalf("AddTask failed: %v", err)
	}

	foundTaskEvent := false
	timer := time.After(1 * time.Second)
	for !foundTaskEvent {
		select {
		case ev := <-ch:
			if ev.Type == store.EventTaskCreated && ev.TaskID == task.ID {
				foundTaskEvent = true
			}
		case <-timer:
			t.Fatal("timed out waiting for EventTaskCreated")
		}
	}
}

func TestMCPUserInstructions(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	// Default: empty string before any save
	if got := st.GetMCPUserInstructions(); got != "" {
		t.Fatalf("expected empty initial instructions, got: %q", got)
	}

	// Save custom instructions
	custom := "6. MY CUSTOM RULE: always prefer simplicity over cleverness."
	if err := st.SaveMCPUserInstructions(custom); err != nil {
		t.Fatalf("SaveMCPUserInstructions failed: %v", err)
	}

	// Retrieve in same store instance
	if got := st.GetMCPUserInstructions(); got != custom {
		t.Fatalf("GetMCPUserInstructions: expected %q, got %q", custom, got)
	}

	// Verify persistence: reload store from same directory
	st2, err := store.NewStore(tmpDir)
	if err != nil {
		t.Fatalf("failed to reload store: %v", err)
	}
	if got := st2.GetMCPUserInstructions(); got != custom {
		t.Fatalf("persisted instructions not loaded: expected %q, got %q", custom, got)
	}

	// Clearing (save empty string) reverts to empty
	if err := st.SaveMCPUserInstructions(""); err != nil {
		t.Fatalf("SaveMCPUserInstructions('') failed: %v", err)
	}
	if got := st.GetMCPUserInstructions(); got != "" {
		t.Fatalf("expected empty after clear, got: %q", got)
	}
}

func TestDeprecateTask(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	projSlug := "deprecate-test"
	_, err := st.CreateProject(projSlug, "Deprecate Test", "Testing deprecation")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	task, err := st.AddTask(projSlug, model.Task{
		Title: "Task to Deprecate",
		Size:  model.SizeM,
		Tier:  model.Tier2,
	})
	if err != nil {
		t.Fatalf("AddTask failed: %v", err)
	}

	// 1. Deprecate the task
	depTask, err := st.DeprecateTask(projSlug, task.ID, true)
	if err != nil {
		t.Fatalf("DeprecateTask failed: %v", err)
	}
	if !depTask.Deprecated || !depTask.Done {
		t.Fatalf("expected task to be deprecated and done, got deprecated=%v done=%v", depTask.Deprecated, depTask.Done)
	}
	if depTask.TerminatedAt == nil {
		t.Fatal("expected TerminatedAt to be set when deprecated")
	}

	// 2. Filter by Deprecated
	trueVal := true
	falseVal := false
	depList, err := st.ListTasks(projSlug, model.TaskFilter{Deprecated: &trueVal})
	if err != nil || len(depList) != 1 {
		t.Fatalf("expected 1 deprecated task, got %d err=%v", len(depList), err)
	}
	activeList, err := st.ListTasks(projSlug, model.TaskFilter{Deprecated: &falseVal})
	if err != nil || len(activeList) != 0 {
		t.Fatalf("expected 0 non-deprecated tasks, got %d err=%v", len(activeList), err)
	}

	// 3. Reopen the task clears deprecation
	reopened, err := st.CompleteTask(projSlug, task.ID, false)
	if err != nil {
		t.Fatalf("CompleteTask reopen failed: %v", err)
	}
	if reopened.Done || reopened.Deprecated {
		t.Fatalf("reopened task should not be done or deprecated, got done=%v deprecated=%v", reopened.Done, reopened.Deprecated)
	}

	// 4. Undeprecate explicitly
	_, _ = st.DeprecateTask(projSlug, task.ID, true)
	undep, err := st.DeprecateTask(projSlug, task.ID, false)
	if err != nil {
		t.Fatalf("Undeprecate failed: %v", err)
	}
	if undep.Deprecated {
		t.Fatal("expected task not to be deprecated after undeprecate")
	}
}

func TestUpdateProjectSpecification(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	projSlug := "spec-test"
	_, err := st.CreateProject(projSlug, "Spec Test", "Testing spec")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	specContent := "# Project Specification\n\n- Scope includes #1 and #2.\n- #3 is out of scope."
	if err := st.UpdateProjectSpecification(projSlug, specContent); err != nil {
		t.Fatalf("UpdateProjectSpecification failed: %v", err)
	}

	spec, err := st.GetProjectSpecification(projSlug)
	if err != nil {
		t.Fatalf("GetProjectSpecification failed: %v", err)
	}
	if spec != specContent {
		t.Fatalf("expected spec %q, got %q", specContent, spec)
	}

	// Verify persistence
	st2, err := store.NewStore(tmpDir)
	if err != nil {
		t.Fatalf("failed to reload store: %v", err)
	}
	spec2, err := st2.GetProjectSpecification(projSlug)
	if err != nil || spec2 != specContent {
		t.Fatalf("reloaded project spec mismatch: %v / %q", err, spec2)
	}
}

func TestUpdateProject(t *testing.T) {
	st, tmpDir := setupTestStore(t)
	defer os.RemoveAll(tmpDir)

	oldSlug := "my-app"
	_, err := st.CreateProject(oldSlug, "My App", "Initial description")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}
	_ = st.SetActiveProject(oldSlug)

	// Add tasks with dependencies
	t1, err := st.AddTask(oldSlug, model.Task{Title: "Task 1"})
	if err != nil {
		t.Fatalf("AddTask failed: %v", err)
	}
	t2, err := st.AddTask(oldSlug, model.Task{Title: "Task 2", DependsOn: []string{t1.ID}})
	if err != nil {
		t.Fatalf("AddTask failed: %v", err)
	}

	// Add spec section
	_, err = st.AddSpecSection(oldSlug, "sec-1", "Overview", "Project overview", 0)
	if err != nil {
		t.Fatalf("AddSpecSection failed: %v", err)
	}

	// 1. Update name and description only
	newName := "Renamed App"
	newDesc := "Updated description"
	upd1, err := st.UpdateProject(oldSlug, model.ProjectUpdate{
		Name:        &newName,
		Description: &newDesc,
	})
	if err != nil {
		t.Fatalf("UpdateProject (name/desc) failed: %v", err)
	}
	if upd1.Name != newName || upd1.Description != newDesc || upd1.Slug != oldSlug {
		t.Fatalf("unexpected project after update: %+v", upd1)
	}

	// 2. Update slug
	newSlug := "new-app-slug"
	upd2, err := st.UpdateProject(oldSlug, model.ProjectUpdate{
		NewSlug: &newSlug,
	})
	if err != nil {
		t.Fatalf("UpdateProject (slug) failed: %v", err)
	}
	if upd2.Slug != newSlug || upd2.Name != newName {
		t.Fatalf("unexpected project after slug rename: %+v", upd2)
	}

	// Old slug should no longer exist
	if _, err := st.GetProject(oldSlug); err == nil {
		t.Fatalf("expected old slug %q to be gone", oldSlug)
	}

	// Active project setting should have been updated
	if act := st.GetActiveProjectSlug(); act != newSlug {
		t.Fatalf("expected active project %q, got %q", newSlug, act)
	}

	// Verify tasks and dependencies migrated to new slug
	tasks, err := st.ListTasks(newSlug, model.TaskFilter{})
	if err != nil || len(tasks) != 2 {
		t.Fatalf("expected 2 tasks in %q, got %d err=%v", newSlug, len(tasks), err)
	}
	var foundT2 bool
	for _, tk := range tasks {
		if tk.ID == t2.ID {
			foundT2 = true
			if len(tk.DependsOn) != 1 || tk.DependsOn[0] != t1.ID {
				t.Fatalf("task 2 dependencies lost: %+v", tk.DependsOn)
			}
		}
	}
	if !foundT2 {
		t.Fatalf("task 2 not found under %q", newSlug)
	}

	// Verify spec section migrated
	secs, err := st.ListSpecSections(newSlug)
	if err != nil {
		t.Fatalf("ListSpecSections failed: %v", err)
	}
	var foundSec bool
	for _, s := range secs {
		if s.ID == "sec-1" {
			foundSec = true
			break
		}
	}
	if !foundSec {
		t.Fatalf("spec section sec-1 missing under %q: %+v", newSlug, secs)
	}

	// 3. Slug collision check
	otherSlug := "other-app"
	_, _ = st.CreateProject(otherSlug, "Other App", "")
	conflictSlug := otherSlug
	if _, err := st.UpdateProject(newSlug, model.ProjectUpdate{NewSlug: &conflictSlug}); err == nil {
		t.Fatal("expected error on slug conflict, got nil")
	}

	// 4. Invalid slug check
	invalidSlug := "bad::slug"
	if _, err := st.UpdateProject(newSlug, model.ProjectUpdate{NewSlug: &invalidSlug}); err == nil {
		t.Fatal("expected error on invalid slug containing ::, got nil")
	}
}
