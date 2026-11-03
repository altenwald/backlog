package cli

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/server"
	"github.com/altenwald/backlog/pkg/store"
	"github.com/go-chi/chi/v5"
)

func TestPrintTasksHierarchically(t *testing.T) {
	tasks := []model.Task{
		{
			ID:    "1",
			Title: "Root Task 1",
			Size:  model.SizeXL,
			Tier:  model.Tier1,
			Done:  true,
		},
		{
			ID:        "2",
			ParentID:  "1",
			Title:     "Child Task 2",
			Size:      model.SizeM,
			Tier:      model.Tier2,
			Assignee:  "manuel",
			DependsOn: []string{"1"},
		},
		{
			ID:        "3",
			ParentID:  "2",
			Title:     "Grandchild Task 3",
			Size:      model.SizeS,
			Tier:      model.Tier3,
			DependsOn: []string{"2"}, // Task 2 is not done -> Task 3 is blocked!
		},
		{
			ID:    "4",
			Title: "Independent Task 4",
			Size:  model.SizeXS,
			Tier:  model.Tier5,
		},
	}

	// Should format and print without crashing
	printTasksHierarchically(tasks)
}

func TestCLICommandsWithStore(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "backlog-cli-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	st, err := store.NewStore(tmpDir)
	if err != nil {
		t.Fatalf("failed to initialize store: %v", err)
	}

	projSlug := "cli-proj"
	_, err = st.CreateProject(projSlug, "CLI Project", "For testing CLI commands")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}
	_ = st.SetActiveProject(projSlug)

	t1, err := st.AddTask(projSlug, model.Task{
		Title: "CLI Task 1",
		Size:  model.SizeM,
		Tier:  model.Tier2,
	})
	if err != nil {
		t.Fatalf("AddTask failed: %v", err)
	}

	_, _ = st.AddTask(projSlug, model.Task{
		Title:     "CLI Task 2 (Blocked)",
		ParentID:  t1.ID,
		DependsOn: []string{t1.ID},
		Size:      model.SizeS,
		Tier:      model.Tier1,
	})

	// Configure CLI flags to point to our test store directory and unused API port
	oldDataDir := flagDataDir
	oldAPIURL := flagAPIURL
	oldProject := flagProject
	defer func() {
		flagDataDir = oldDataDir
		flagAPIURL = oldAPIURL
		flagProject = oldProject
	}()

	flagDataDir = tmpDir
	flagAPIURL = "http://127.0.0.1:59999" // unreachable port so it uses local store
	flagProject = projSlug

	// 1. Test projects command
	err = projectsCmd.RunE(projectsCmd, []string{})
	if err != nil {
		t.Fatalf("projectsCmd failed: %v", err)
	}

	// 2. Test summary command
	err = summaryCmd.RunE(summaryCmd, []string{})
	if err != nil {
		t.Fatalf("summaryCmd failed: %v", err)
	}

	// 3. Test list command
	err = listCmd.RunE(listCmd, []string{})
	if err != nil {
		t.Fatalf("listCmd failed: %v", err)
	}

	// 4. Test list with filters
	flagTier = 2
	err = listCmd.RunE(listCmd, []string{})
	if err != nil {
		t.Fatalf("listCmd with tier failed: %v", err)
	}

	flagTier = 0
	flagBlocked = "true"
	err = listCmd.RunE(listCmd, []string{})
	if err != nil {
		t.Fatalf("listCmd with blocked failed: %v", err)
	}

	// 5. Test missing project error
	flagProject = ""
	err = listCmd.RunE(listCmd, []string{})
	if err == nil || !strings.Contains(err.Error(), "must specify a project") {
		t.Fatalf("expected error about specifying a project, got: %v", err)
	}
	err = summaryCmd.RunE(summaryCmd, []string{})
	if err == nil || !strings.Contains(err.Error(), "must specify a project") {
		t.Fatalf("expected error about specifying a project, got: %v", err)
	}
}

func TestResolveProject(t *testing.T) {
	// Branch 1: CLI flag takes priority
	got := resolveProject("my-proj")
	if got != "my-proj" {
		t.Fatalf("expected my-proj, got %s", got)
	}

	// Branch 2: BACKLOG_PROJECT env var used when flag is empty
	t.Setenv("BACKLOG_PROJECT", "env-proj")
	got = resolveProject("")
	if got != "env-proj" {
		t.Fatalf("expected env-proj from env var, got %s", got)
	}

	// Branch 3: Both empty -> returns ""
	t.Setenv("BACKLOG_PROJECT", "")
	got = resolveProject("")
	if got != "" {
		t.Fatalf("expected empty string, got %s", got)
	}
}

func TestCLISettingsCommands(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "backlog-cli-settings-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	oldDataDir := flagDataDir
	oldAPIURL := flagAPIURL
	defer func() {
		flagDataDir = oldDataDir
		flagAPIURL = oldAPIURL
	}()

	flagDataDir = tmpDir
	flagAPIURL = "http://127.0.0.1:59998" // unreachable -> uses local store

	// 1. Get initial settings (store mode)
	if err := settingsGetCmd.RunE(settingsGetCmd, []string{}); err != nil {
		t.Fatalf("settingsGetCmd failed: %v", err)
	}

	// 2. Set custom instructions (store mode)
	custom := "8. CLI RULE: maintain 100% tests."
	if err := settingsSetCmd.RunE(settingsSetCmd, []string{custom}); err != nil {
		t.Fatalf("settingsSetCmd failed: %v", err)
	}

	// 3. Get updated settings (store mode)
	if err := settingsGetCmd.RunE(settingsGetCmd, []string{}); err != nil {
		t.Fatalf("settingsGetCmd after set failed: %v", err)
	}

	// 4. Reset instructions (store mode)
	if err := settingsResetCmd.RunE(settingsResetCmd, []string{}); err != nil {
		t.Fatalf("settingsResetCmd failed: %v", err)
	}

	// 5. Test resolveInstructionsArg
	argVal, err := resolveInstructionsArg("plain text")
	if err != nil || argVal != "plain text" {
		t.Fatalf("expected plain text, got %q err=%v", argVal, err)
	}

	r, w, err := os.Pipe()
	if err == nil {
		_, _ = w.Write([]byte("from stdin"))
		_ = w.Close()
		oldStdin := os.Stdin
		os.Stdin = r
		stdinVal, stdinErr := resolveInstructionsArg("-")
		os.Stdin = oldStdin
		_ = r.Close()
		if stdinErr != nil || stdinVal != "from stdin" {
			t.Fatalf("expected from stdin, got %q err=%v", stdinVal, stdinErr)
		}
	}

	// 6. Test with running HTTP server (daemon mode)
	st, err := store.NewStore(tmpDir)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	router := chi.NewRouter()
	h := server.NewAPIHandler(st)
	h.RegisterRoutes(router)
	ts := httptest.NewServer(router)
	defer ts.Close()

	flagAPIURL = ts.URL

	if err := settingsGetCmd.RunE(settingsGetCmd, []string{}); err != nil {
		t.Fatalf("settingsGetCmd via HTTP failed: %v", err)
	}
	if err := settingsSetCmd.RunE(settingsSetCmd, []string{"daemon instructions"}); err != nil {
		t.Fatalf("settingsSetCmd via HTTP failed: %v", err)
	}
	if err := settingsGetCmd.RunE(settingsGetCmd, []string{}); err != nil {
		t.Fatalf("settingsGetCmd via HTTP after set failed: %v", err)
	}
	if err := settingsResetCmd.RunE(settingsResetCmd, []string{}); err != nil {
		t.Fatalf("settingsResetCmd via HTTP failed: %v", err)
	}
}

func TestCLIDeprecateCommand(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "backlog-cli-dep-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	st, err := store.NewStore(tmpDir)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	_, _ = st.CreateProject("dep-cli-proj", "Dep CLI", "")
	task, _ := st.AddTask("dep-cli-proj", model.Task{Title: "CLI Dep Task", Tier: model.Tier2, Size: model.SizeS})

	router := chi.NewRouter()
	h := server.NewAPIHandler(st)
	h.RegisterRoutes(router)
	ts := httptest.NewServer(router)
	defer ts.Close()

	oldAPIURL := flagAPIURL
	oldProject := flagProject
	defer func() {
		flagAPIURL = oldAPIURL
		flagProject = oldProject
	}()

	flagAPIURL = ts.URL
	flagProject = "dep-cli-proj"

	if err := deprecateCmd.RunE(deprecateCmd, []string{task.ID}); err != nil {
		t.Fatalf("deprecateCmd failed: %v", err)
	}

	tasks, _ := st.ListTasks("dep-cli-proj", model.TaskFilter{})
	if len(tasks) != 1 || !tasks[0].Deprecated || !tasks[0].Done {
		t.Fatalf("expected task deprecated, got %+v", tasks)
	}
}

func TestCLISpecCommand(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "backlog-cli-spec-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	st, err := store.NewStore(tmpDir)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	_, _ = st.CreateProject("spec-cli-proj", "Spec CLI", "")

	oldDataDir := flagDataDir
	oldAPIURL := flagAPIURL
	oldProject := flagProject
	defer func() {
		flagDataDir = oldDataDir
		flagAPIURL = oldAPIURL
		flagProject = oldProject
	}()

	flagDataDir = tmpDir
	flagAPIURL = "http://127.0.0.1:9999" // unreachable so it uses store mode
	flagProject = ""

	// 1. Missing project error
	if err := specGetCmd.RunE(specGetCmd, []string{}); err == nil {
		t.Fatal("expected error with missing project")
	}
	if err := specSetCmd.RunE(specSetCmd, []string{"some spec"}); err == nil {
		t.Fatal("expected error with missing project")
	}

	flagProject = "spec-cli-proj"

	// 2. Initial empty spec
	if err := specGetCmd.RunE(specGetCmd, []string{}); err != nil {
		t.Fatalf("specGetCmd failed: %v", err)
	}

	// 3. Set spec via text arg
	testSpec := "# Spec V1\n- Feature A (#1)\n- Feature B (#2)"
	if err := specSetCmd.RunE(specSetCmd, []string{testSpec}); err != nil {
		t.Fatalf("specSetCmd failed: %v", err)
	}

	// 4. Verify spec via get
	if err := specCmd.RunE(specCmd, []string{}); err != nil {
		t.Fatalf("specCmd failed: %v", err)
	}

	stReloaded, _ := store.NewStore(tmpDir)
	spec, _ := stReloaded.GetProjectSpecification("spec-cli-proj")
	if spec != testSpec {
		t.Fatalf("expected spec %q, got %q", testSpec, spec)
	}

	// 5. Set spec via file flag
	specFilePath := filepath.Join(tmpDir, "spec.md")
	fileContent := "# Spec from File\n- Details here"
	_ = os.WriteFile(specFilePath, []byte(fileContent), 0644)

	flagSpecFile = specFilePath
	if err := specSetCmd.RunE(specSetCmd, []string{}); err != nil {
		t.Fatalf("specSetCmd with -f failed: %v", err)
	}
	flagSpecFile = ""

	stReloaded, _ = store.NewStore(tmpDir)
	spec, _ = stReloaded.GetProjectSpecification("spec-cli-proj")
	if spec != fileContent {
		t.Fatalf("expected spec from file %q, got %q", fileContent, spec)
	}

	// 6. Set spec via file as argument
	_ = os.WriteFile(specFilePath, []byte("# Spec via file arg"), 0644)
	if err := specSetCmd.RunE(specSetCmd, []string{specFilePath}); err != nil {
		t.Fatalf("specSetCmd with file arg failed: %v", err)
	}
	stReloaded, _ = store.NewStore(tmpDir)
	spec, _ = stReloaded.GetProjectSpecification("spec-cli-proj")
	if spec != "# Spec via file arg" {
		t.Fatalf("expected spec %q, got %q", "# Spec via file arg", spec)
	}

	// 7. Set spec via stdin
	r, w, err := os.Pipe()
	if err == nil {
		_, _ = w.Write([]byte("# Spec via Stdin"))
		_ = w.Close()
		oldStdin := os.Stdin
		os.Stdin = r
		err = specSetCmd.RunE(specSetCmd, []string{"-"})
		os.Stdin = oldStdin
		_ = r.Close()
		if err != nil {
			t.Fatalf("specSetCmd with stdin failed: %v", err)
		}
		stReloaded, _ = store.NewStore(tmpDir)
		spec, _ = stReloaded.GetProjectSpecification("spec-cli-proj")
		if spec != "# Spec via Stdin" {
			t.Fatalf("expected spec from stdin %q, got %q", "# Spec via Stdin", spec)
		}
	}

	// 8. Missing content error
	if err := specSetCmd.RunE(specSetCmd, []string{}); err == nil {
		t.Fatal("expected error with no content")
	}

	// 9. HTTP daemon mode
	router := chi.NewRouter()
	h := server.NewAPIHandler(st)
	h.RegisterRoutes(router)
	ts := httptest.NewServer(router)
	defer ts.Close()

	flagAPIURL = ts.URL
	if err := specSetCmd.RunE(specSetCmd, []string{"# Daemon Spec"}); err != nil {
		t.Fatalf("specSetCmd via daemon failed: %v", err)
	}
	if err := specGetCmd.RunE(specGetCmd, []string{}); err != nil {
		t.Fatalf("specGetCmd via daemon failed: %v", err)
	}
	spec, _ = st.GetProjectSpecification("spec-cli-proj")
	if spec != "# Daemon Spec" {
		t.Fatalf("expected daemon spec %q, got %q", "# Daemon Spec", spec)
	}
}

func TestCLIProjectEdit(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "backlog-cli-edit-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	flagDataDir = tmpDir
	flagAPIURL = "http://127.0.0.1:0"

	st, err := store.NewStore(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateProject("cli-edit", "CLI Edit Proj", "Initial desc")
	if err != nil {
		t.Fatal(err)
	}

	// 1. Direct store edit name and description
	editProjName = "Updated Name"
	editProjDesc = "Updated Desc"
	_ = projectEditCmd.Flags().Set("name", "Updated Name")
	_ = projectEditCmd.Flags().Set("desc", "Updated Desc")
	if err := projectEditCmd.RunE(projectEditCmd, []string{"cli-edit"}); err != nil {
		t.Fatalf("projectEditCmd direct store failed: %v", err)
	}

	p, err := st.GetProject("cli-edit")
	if err != nil || p.Name != "Updated Name" || p.Description != "Updated Desc" {
		t.Fatalf("unexpected project after direct edit: %+v err=%v", p, err)
	}

	// 2. HTTP daemon edit slug
	router := chi.NewRouter()
	h := server.NewAPIHandler(st)
	h.RegisterRoutes(router)
	ts := httptest.NewServer(router)
	defer ts.Close()

	flagAPIURL = ts.URL
	editProjSlug = "cli-edited-slug"
	_ = projectEditCmd.Flags().Set("slug", "cli-edited-slug")
	if err := projectEditCmd.RunE(projectEditCmd, []string{"cli-edit"}); err != nil {
		t.Fatalf("projectEditCmd daemon failed: %v", err)
	}

	if _, err := st.GetProject("cli-edit"); err == nil {
		t.Fatal("expected old slug to be gone")
	}
	p2, err := st.GetProject("cli-edited-slug")
	if err != nil || p2.Slug != "cli-edited-slug" {
		t.Fatalf("unexpected project after daemon slug edit: %+v err=%v", p2, err)
	}
}
