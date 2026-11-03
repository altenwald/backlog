package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/altenwald/backlog/pkg/client"
	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/store"
	"github.com/go-chi/chi/v5"
)

func TestMCPServerTools(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "backlog-mcp-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	st, err := store.NewStore(tempDir)
	if err != nil {
		t.Fatal(err)
	}

	srv := NewMCPServer(st)
	if srv == nil {
		t.Fatal("expected non-nil MCP server")
	}

	// 0. Create test project
	_, err = st.CreateProject("testproj", "Test Project", "Testing")
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetActiveProject("testproj")

	// 1. Add Task with assignee & resolution
	task, err := st.AddTask("testproj", model.Task{
		Title:       "Test Task MCP",
		Description: "Test description",
		Size:        model.SizeM,
		Tier:        model.Tier1,
		Assignee:    "claude",
		Resolution:  "initial notes",
	})
	if err != nil {
		t.Fatal(err)
	}
	if task.Assignee != "claude" {
		t.Fatalf("expected assignee 'claude', got '%s'", task.Assignee)
	}
	if task.InsertedAt.IsZero() || task.UpdatedAt.IsZero() {
		t.Fatal("expected InsertedAt and UpdatedAt to be set")
	}

	// 2. Assign task to antigravity
	assigned, err := st.AssignTask("testproj", task.ID, "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	if assigned.Assignee != "antigravity" {
		t.Fatalf("expected assignee 'antigravity', got '%s'", assigned.Assignee)
	}

	// 3. List tasks filtered by assignee
	assigneeFilter := "antigravity"
	tasks, err := st.ListTasks("testproj", model.TaskFilter{Assignee: &assigneeFilter})
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) == 0 || tasks[0].Assignee != "antigravity" {
		t.Fatalf("expected tasks matching assignee antigravity, got %+v", tasks)
	}

	// 4. Complete task with resolution
	completed, err := st.CompleteTask("testproj", task.ID, true, "Implemented cleanly via commit xyz")
	if err != nil {
		t.Fatal(err)
	}
	if !completed.Done || completed.Resolution != "Implemented cleanly via commit xyz" {
		t.Fatalf("expected done with resolution, got %+v", completed)
	}
	if completed.TerminatedAt == nil || completed.TerminatedAt.IsZero() {
		t.Fatal("expected TerminatedAt to be set when completed")
	}

	// Verify JSON serialization includes inserted_at, updated_at, terminated_at, assignee and resolution
	data, err := json.Marshal(completed)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(data, &m)
	if m["assignee"] != "antigravity" {
		t.Fatalf("JSON missing assignee field: %s", string(data))
	}
	if m["resolution"] != "Implemented cleanly via commit xyz" {
		t.Fatalf("JSON missing resolution field: %s", string(data))
	}
	if _, ok := m["inserted_at"]; !ok {
		t.Fatalf("JSON missing inserted_at field: %s", string(data))
	}
	if _, ok := m["updated_at"]; !ok {
		t.Fatalf("JSON missing updated_at field: %s", string(data))
	}
	if _, ok := m["terminated_at"]; !ok {
		t.Fatalf("JSON missing terminated_at field: %s", string(data))
	}

	// 5. Test MCP Initialize returns instructions
	initMsg := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test-client","version":"1.0"}}}`)
	resp := srv.HandleMessage(context.Background(), initMsg)
	respBytes, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var initResp struct {
		Result struct {
			Instructions string `json:"instructions"`
		} `json:"result"`
	}
	if err := json.Unmarshal(respBytes, &initResp); err != nil {
		t.Fatal(err)
	}
	if initResp.Result.Instructions == "" {
		t.Fatal("expected instructions in initialize response")
	}

	// 6. Test create_project tool
	createMsg := []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"create_project","arguments":{"slug":"newproj","name":"New Project","description":"Desc"}}}`)
	createResp := srv.HandleMessage(context.Background(), createMsg)
	createRespBytes, err := json.Marshal(createResp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(createRespBytes), "created successfully") {
		t.Fatalf("expected created successfully, got %s", string(createRespBytes))
	}

	// 6b. Test update_project tool
	updateProjMsg := []byte(`{"jsonrpc":"2.0","id":21,"method":"tools/call","params":{"name":"update_project","arguments":{"project":"newproj","name":"Updated MCP Project"}}}`)
	updateProjResp := srv.HandleMessage(context.Background(), updateProjMsg)
	updateProjRespBytes, err := json.Marshal(updateProjResp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updateProjRespBytes), "updated successfully") {
		t.Fatalf("expected updated successfully, got %s", string(updateProjRespBytes))
	}

	// 7. Test add_task with parent_id and depends_on via MCP
	addTaskMsg := []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"add_task","arguments":{"project":"newproj","title":"MCP Root","tier":2,"size":"M"}}}`)
	addResp := srv.HandleMessage(context.Background(), addTaskMsg)
	addRespBytes, _ := json.Marshal(addResp)
	if !strings.Contains(string(addRespBytes), "Task created in 'newproj'") {
		t.Fatalf("expected task created, got %s", string(addRespBytes))
	}

	addSubMsg := []byte(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"add_task","arguments":{"project":"newproj","title":"MCP Child","parent_id":"1","depends_on":"1","tier":1,"size":"S"}}}`)
	addSubResp := srv.HandleMessage(context.Background(), subTaskBytes(srv, addSubMsg))
	_ = addSubResp

	// 8. Test list_tasks via MCP with blocked filter
	listMsg := []byte(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"list_tasks","arguments":{"project":"newproj","blocked":true}}}`)
	listResp := srv.HandleMessage(context.Background(), listMsg)
	listRespBytes, _ := json.Marshal(listResp)
	if !strings.Contains(string(listRespBytes), "MCP Child") {
		t.Fatalf("expected blocked list to contain MCP Child, got %s", string(listRespBytes))
	}

	// 9. Test update_task via MCP
	updateMsg := []byte(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"update_task","arguments":{"project":"newproj","task_id":"1","title":"MCP Root Updated"}}}`)
	updateResp := srv.HandleMessage(context.Background(), updateMsg)
	updateRespBytes, _ := json.Marshal(updateResp)
	if !strings.Contains(string(updateRespBytes), "updated in 'newproj'") {
		t.Fatalf("expected task updated, got %s", string(updateRespBytes))
	}

	// 10. Test get_summary & get_top_priorities via MCP
	sumMsg := []byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"get_summary","arguments":{"project":"newproj"}}}`)
	sumResp := srv.HandleMessage(context.Background(), sumMsg)
	sumRespBytes, _ := json.Marshal(sumResp)
	if !strings.Contains(string(sumRespBytes), "total_tasks") {
		t.Fatalf("expected summary json, got %s", string(sumRespBytes))
	}

	topMsg := []byte(`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"get_top_priorities","arguments":{"project":"newproj","limit":2}}}`)
	topResp := srv.HandleMessage(context.Background(), topMsg)
	topRespBytes, _ := json.Marshal(topResp)
	if !strings.Contains(string(topRespBytes), "MCP Root") {
		t.Fatalf("expected top priorities, got %s", string(topRespBytes))
	}

	// 11. Test list_projects & verify project is required for task tools via MCP
	listProjsMsg := []byte(`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"list_projects","arguments":{}}}`)
	listProjsResp := srv.HandleMessage(context.Background(), listProjsMsg)
	listProjsBytes, _ := json.Marshal(listProjsResp)
	if !strings.Contains(string(listProjsBytes), "newproj") {
		t.Fatalf("expected newproj in list, got %s", string(listProjsBytes))
	}

	// Calling list_tasks without project must fail with error
	noProjMsg := []byte(`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"list_tasks","arguments":{}}}`)
	noProjResp := srv.HandleMessage(context.Background(), noProjMsg)
	noProjBytes, _ := json.Marshal(noProjResp)
	if !strings.Contains(string(noProjBytes), "parameter 'project' is required") {
		t.Fatalf("expected error when project is missing, got %s", string(noProjBytes))
	}

	// Verify set_active_project tool is removed (tool not found)
	setActiveMsg := []byte(`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"set_active_project","arguments":{"project":"newproj"}}}`)
	setActiveResp := srv.HandleMessage(context.Background(), setActiveMsg)
	setActiveBytes, _ := json.Marshal(setActiveResp)
	if !strings.Contains(string(setActiveBytes), "not found") && !strings.Contains(string(setActiveBytes), "Unknown tool") {
		t.Fatalf("expected tool not found for set_active_project, got %s", string(setActiveBytes))
	}

	// 12. Test complete_task via MCP
	completeMsg := []byte(`{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"complete_task","arguments":{"project":"newproj","task_id":"1","resolution":"done via mcp"}}}`)
	completeResp := srv.HandleMessage(context.Background(), completeMsg)
	completeBytes, _ := json.Marshal(completeResp)
	if !strings.Contains(string(completeBytes), "completed in 'newproj'") {
		t.Fatalf("expected completed, got %s", string(completeBytes))
	}
}

func subTaskBytes(srv any, msg []byte) []byte {
	return msg
}

func TestMCPServerWithClientBackend(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "backlog-mcp-client-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	st, err := store.NewStore(tempDir)
	if err != nil {
		t.Fatal(err)
	}

	r := chi.NewRouter()
	api := NewAPIHandler(st)
	api.RegisterRoutes(r)
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		jsonResponse(w, http.StatusOK, map[string]any{"status": "ok"})
	})

	ts := httptest.NewServer(r)
	defer ts.Close()

	c := client.NewClient(ts.URL)
	if !c.IsServerRunning() {
		t.Fatal("expected test server to be running")
	}

	be := NewClientBackend(c)
	srv := NewMCPServerWithBackend(be)

	// Create project via MCP through clientBackend
	createMsg := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_project","arguments":{"slug":"testhttp","name":"HTTP Test","description":"Testing HTTP MCP"}}}`)
	createResp := srv.HandleMessage(context.Background(), createMsg)
	createRespBytes, _ := json.Marshal(createResp)
	if !strings.Contains(string(createRespBytes), "created successfully") {
		t.Fatalf("expected created successfully, got %s", string(createRespBytes))
	}

	// 6b. Test update_project tool
	updateProjMsg := []byte(`{"jsonrpc":"2.0","id":21,"method":"tools/call","params":{"name":"update_project","arguments":{"project":"testhttp","name":"Updated HTTP Project"}}}`)
	updateProjResp := srv.HandleMessage(context.Background(), updateProjMsg)
	updateProjRespBytes, err := json.Marshal(updateProjResp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updateProjRespBytes), "updated successfully") {
		t.Fatalf("expected updated successfully, got %s", string(updateProjRespBytes))
	}

	// Add task via MCP through clientBackend
	addMsg := []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"add_task","arguments":{"project":"testhttp","title":"Task via HTTP MCP","tier":1,"size":"S"}}}`)
	addResp := srv.HandleMessage(context.Background(), addMsg)
	addRespBytes, _ := json.Marshal(addResp)
	if !strings.Contains(string(addRespBytes), "Task created in 'testhttp'") {
		t.Fatalf("expected task created, got %s", string(addRespBytes))
	}

	// Verify it was persisted to in-memory store and disk
	tasks, err := st.ListTasks("testhttp", model.TaskFilter{})
	if err != nil || len(tasks) != 1 {
		t.Fatalf("expected 1 task in store, got %d (err: %v)", len(tasks), err)
	}

	// Delete project via MCP through clientBackend
	deleteMsg := []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"delete_project","arguments":{"project":"testhttp"}}}`)
	deleteResp := srv.HandleMessage(context.Background(), deleteMsg)
	deleteRespBytes, _ := json.Marshal(deleteResp)
	if !strings.Contains(string(deleteRespBytes), "deleted successfully") {
		t.Fatalf("expected deleted successfully, got %s", string(deleteRespBytes))
	}

	// Verify it was deleted from store
	if _, err := st.GetProject("testhttp"); err == nil {
		t.Fatal("expected project 'testhttp' to be deleted from store")
	}
}

func TestBuildInstructions(t *testing.T) {
	// Empty input -> core + default user instructions
	full := BuildInstructions("")
	if !strings.Contains(full, BacklogCoreInstructions) {
		t.Fatal("BuildInstructions('') should contain BacklogCoreInstructions")
	}
	if !strings.Contains(full, strings.TrimSpace(BacklogDefaultUserInstructions)) {
		t.Fatal("BuildInstructions('') should contain BacklogDefaultUserInstructions when no custom text given")
	}

	// Custom input -> core + custom (NOT the default)
	custom := "9. ALWAYS write code in Erlang."
	result := BuildInstructions(custom)
	if !strings.Contains(result, BacklogCoreInstructions) {
		t.Fatal("BuildInstructions(custom) should still contain BacklogCoreInstructions")
	}
	if !strings.Contains(result, custom) {
		t.Fatalf("BuildInstructions(custom) should contain custom text, got: %q", result)
	}
	if strings.Contains(result, strings.TrimSpace(BacklogDefaultUserInstructions)) {
		t.Fatal("BuildInstructions(custom) should NOT contain default user instructions when custom text is provided")
	}

	// Whitespace-only input treated as empty -> falls back to default
	wsResult := BuildInstructions("   \n  ")
	if !strings.Contains(wsResult, strings.TrimSpace(BacklogDefaultUserInstructions)) {
		t.Fatal("BuildInstructions with whitespace-only should fall back to default user instructions")
	}
}

func TestMCPSettingsTools(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "backlog-mcp-settings-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	st, err := store.NewStore(tempDir)
	if err != nil {
		t.Fatal(err)
	}

	srv := NewMCPServer(st)

	// 1. Call get_settings initially
	getMsg := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_settings","arguments":{}}}`)
	getResp := srv.HandleMessage(context.Background(), getMsg)
	getRespBytes, _ := json.Marshal(getResp)
	if !strings.Contains(string(getRespBytes), "core_instructions") || !strings.Contains(string(getRespBytes), "using_default") {
		t.Fatalf("unexpected get_settings response: %s", string(getRespBytes))
	}

	// 2. Call update_settings with custom instructions
	updateMsg := []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"update_settings","arguments":{"instructions":"7. CUSTOM RULE: always do TDD."}}}`)
	updateResp := srv.HandleMessage(context.Background(), updateMsg)
	updateRespBytes, _ := json.Marshal(updateResp)
	if !strings.Contains(string(updateRespBytes), "Settings updated successfully") {
		t.Fatalf("expected settings updated, got %s", string(updateRespBytes))
	}

	// 3. Verify in store
	if st.GetMCPUserInstructions() != "7. CUSTOM RULE: always do TDD." {
		t.Fatalf("expected custom instructions in store, got %q", st.GetMCPUserInstructions())
	}

	// 4. Call get_settings again, verify custom instructions reflected
	getResp2 := srv.HandleMessage(context.Background(), getMsg)
	getResp2Bytes, _ := json.Marshal(getResp2)
	if !strings.Contains(string(getResp2Bytes), "always do TDD") {
		t.Fatalf("expected get_settings to contain custom rule, got %s", string(getResp2Bytes))
	}

	// 5. Reset settings using reset_to_default
	resetMsg := []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"update_settings","arguments":{"reset_to_default":true}}}`)
	resetResp := srv.HandleMessage(context.Background(), resetMsg)
	resetRespBytes, _ := json.Marshal(resetResp)
	if !strings.Contains(string(resetRespBytes), "Settings reset to default") {
		t.Fatalf("expected settings reset, got %s", string(resetRespBytes))
	}

	// 6. Verify in store
	if st.GetMCPUserInstructions() != "" {
		t.Fatalf("expected empty custom instructions in store, got %q", st.GetMCPUserInstructions())
	}
}

func TestMCPDeprecateAndSpecTools(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "backlog-mcp-dep-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	st, err := store.NewStore(tempDir)
	if err != nil {
		t.Fatal(err)
	}

	_, _ = st.CreateProject("specproj", "Spec Proj", "Desc")
	task, _ := st.AddTask("specproj", model.Task{Title: "Task to deprecate via MCP", Tier: model.Tier2, Size: model.SizeS})

	srv := NewMCPServer(st)

	// 1. deprecate_task tool
	depMsg := []byte(`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"deprecate_task","arguments":{"project":"specproj","task_id":"` + task.ID + `","deprecated":true}}}`)
	depResp := srv.HandleMessage(context.Background(), depMsg)
	depRespBytes, _ := json.Marshal(depResp)
	if !strings.Contains(string(depRespBytes), "is now deprecated") {
		t.Fatalf("expected deprecated message, got %s", string(depRespBytes))
	}

	// Verify task in store
	tasks, _ := st.ListTasks("specproj", model.TaskFilter{})
	if len(tasks) != 1 || !tasks[0].Deprecated || !tasks[0].Done {
		t.Fatalf("expected task deprecated in store, got %+v", tasks)
	}

	// 2. update_project_spec tool
	updateSpecMsg := []byte(`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"update_project_spec","arguments":{"project":"specproj","specification":"# Composite Spec\nReferences #1"}}}`)
	updateSpecResp := srv.HandleMessage(context.Background(), updateSpecMsg)
	updateSpecRespBytes, _ := json.Marshal(updateSpecResp)
	if !strings.Contains(string(updateSpecRespBytes), "updated successfully") {
		t.Fatalf("expected spec updated, got %s", string(updateSpecRespBytes))
	}

	call := func(id int, name, args string) string {
		msg := []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, id, name, args))
		out, _ := json.Marshal(srv.HandleMessage(context.Background(), msg))
		return string(out)
	}

	// 3. get_project_spec without sections returns the main page and the page list
	if out := call(12, "get_project_spec", `{"project":"specproj"}`); !strings.Contains(out, `\"pages\"`) || !strings.Contains(out, "Composite Spec") {
		t.Fatalf("expected main page and page list, got %s", out)
	}
	if out := call(13, "get_project_spec", `{"project":"specproj","full":true}`); !strings.Contains(out, "Composite Spec") {
		t.Fatalf("expected full spec, got %s", out)
	}

	// 4. per-section tools
	if out := call(14, "add_spec_section", `{"project":"specproj","title":"Scope","body":"Only #1"}`); !strings.Contains(out, "'scope' added") {
		t.Fatalf("expected section added, got %s", out)
	}
	if out := call(15, "update_spec_section", `{"project":"specproj","section":"scope","body":"Only #1 and #2"}`); !strings.Contains(out, "updated") {
		t.Fatalf("expected section updated, got %s", out)
	}
	if out := call(16, "move_spec_section", `{"project":"specproj","section":"scope","position":1}`); !strings.Contains(out, "moved") {
		t.Fatalf("expected section moved, got %s", out)
	}
	if out := call(20, "get_project_spec", `{"project":"specproj"}`); !strings.Contains(out, `\"unlinked\": [\n    \"scope\"`) {
		t.Fatalf("expected scope to be reported as unlinked, got %s", out)
	}
	if out := call(21, "add_spec_section", `{"project":"specproj","section":"from-link","title":"From link"}`); !strings.Contains(out, "'from-link' added") {
		t.Fatalf("expected page created with given id, got %s", out)
	}
	if out := call(17, "get_project_spec", `{"project":"specproj","sections":["scope"]}`); !strings.Contains(out, "Only #1 and #2") || strings.Contains(out, "Composite Spec") {
		t.Fatalf("expected only the scope section, got %s", out)
	}
	if out := call(18, "delete_spec_section", `{"project":"specproj","section":"scope"}`); !strings.Contains(out, "deleted") {
		t.Fatalf("expected section deleted, got %s", out)
	}
	if out := call(19, "update_spec_section", `{"project":"specproj","section":"scope","body":"x"}`); !strings.Contains(out, "not found") {
		t.Fatalf("expected not found error, got %s", out)
	}
}

// Exercise the actual MCP request and persisted state, including the HTTP hop
// where an empty dependency list used to disappear during JSON encoding.
func TestMCPUpdateTaskPartialFields(t *testing.T) {
	for _, transport := range []string{"store", "http"} {
		t.Run(transport, func(t *testing.T) {
			cases := []struct {
				name             string
				args             map[string]any
				wantDescription  string
				wantDependencies []string
			}{
				{"title only", map[string]any{"title": "Renamed"}, "Original description", []string{"1"}},
				{"resolution only", map[string]any{"resolution": "Moved to Dymmer"}, "Original description", []string{"1"}},
				{"replace description", map[string]any{"description": "New description"}, "New description", []string{"1"}},
				{"clear description", map[string]any{"description": ""}, "", []string{"1"}},
				{"clear dependencies with none", map[string]any{"depends_on": "none"}, "Original description", nil},
				{"clear dependencies with clear", map[string]any{"depends_on": "clear"}, "Original description", nil},
				{"clear dependencies with array", map[string]any{"depends_on": []string{}}, "Original description", nil},
				{"replace dependencies", map[string]any{"depends_on": "2"}, "Original description", []string{"2"}},
				{"replace dependencies with array", map[string]any{"depends_on": []string{"2"}}, "Original description", []string{"2"}},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					dir := t.TempDir()
					st, err := store.NewStore(dir)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := st.CreateProject("test", "Test", ""); err != nil {
						t.Fatal(err)
					}
					for _, title := range []string{"Dependency", "Replacement"} {
						if _, err := st.AddTask("test", model.Task{Title: title, Size: model.SizeS, Tier: model.Tier1}); err != nil {
							t.Fatal(err)
						}
					}
					task, err := st.AddTask("test", model.Task{Title: "Original", Description: "Original description", DependsOn: []string{"1"}, Size: model.SizeM, Tier: model.Tier2})
					if err != nil {
						t.Fatal(err)
					}
					var be Backend = NewStoreBackend(st)
					if transport == "http" {
						r := chi.NewRouter()
						NewAPIHandler(st).RegisterRoutes(r)
						ts := httptest.NewServer(r)
						defer ts.Close()
						be = NewClientBackend(client.NewClient(ts.URL))
					}
					tc.args["project"] = "test"
					tc.args["task_id"] = task.ID
					msg, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "update_task", "arguments": tc.args}})
					if err != nil {
						t.Fatal(err)
					}
					resp := NewMCPServerWithBackend(be).HandleMessage(context.Background(), msg)
					data, err := json.Marshal(resp)
					if err != nil {
						t.Fatal(err)
					}
					if !strings.Contains(string(data), "updated in 'test'") {
						t.Fatalf("update failed: %s", data)
					}
					// Reopen the store to verify the changes survived persistence.
					reloaded, err := store.NewStore(dir)
					if err != nil {
						t.Fatal(err)
					}
					tasks, err := reloaded.ListTasks("test", model.TaskFilter{})
					if err != nil {
						t.Fatal(err)
					}
					var got *model.Task
					for i := range tasks {
						if tasks[i].ID == task.ID {
							got = &tasks[i]
						}
					}
					if got == nil {
						t.Fatal("updated task missing")
					}
					if got.Description != tc.wantDescription {
						t.Errorf("description = %q, want %q", got.Description, tc.wantDescription)
					}
					if strings.Join(got.DependsOn, ",") != strings.Join(tc.wantDependencies, ",") {
						t.Errorf("dependencies = %v, want %v", got.DependsOn, tc.wantDependencies)
					}
					if title, ok := tc.args["title"]; ok && got.Title != title {
						t.Errorf("title = %q, want %q", got.Title, title)
					}
					if resolution, ok := tc.args["resolution"]; ok && got.Resolution != resolution {
						t.Errorf("resolution = %q, want %q", got.Resolution, resolution)
					}
				})
			}
		})
	}
}

func TestMCPScheduledAndRecurringTasks(t *testing.T) {
	dir := t.TempDir()
	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProject("schedproj", "Scheduled Project", ""); err != nil {
		t.Fatal(err)
	}

	srv := NewMCPServer(st)

	call := func(id int, tool string, args string) string {
		msg := []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"%s","arguments":%s}}`, id, tool, args))
		resp := srv.HandleMessage(context.Background(), msg)
		data, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	// 1. Add scheduled recurring task via MCP
	pastDue := time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339)
	addArgs := fmt.Sprintf(`{"project":"schedproj","title":"Overdue Recurring Task","tier":1,"size":"S","assignee":"claude","due_at":"%s","recurrence":"daily"}`, pastDue)
	out := call(1, "add_task", addArgs)
	if !strings.Contains(out, "Task created in 'schedproj'") {
		t.Fatalf("add_task failed: %s", out)
	}

	// Verify task stored
	tasks, err := st.ListTasks("schedproj", model.TaskFilter{})
	if err != nil || len(tasks) != 1 {
		t.Fatalf("expected 1 task, got %v (err: %v)", tasks, err)
	}
	task1 := tasks[0]
	if task1.DueAt == nil || task1.Recurrence == nil {
		t.Fatalf("expected DueAt and Recurrence to be populated, got %+v", task1)
	}
	if task1.Recurrence.Cadence != model.CadenceDaily {
		t.Fatalf("expected daily cadence, got %v", task1.Recurrence.Cadence)
	}

	// 2. Call list_tasks and check for proactive alert banner
	listOut := call(2, "list_tasks", `{"project":"schedproj"}`)
	if !strings.Contains(listOut, "🚨 PROACTIVE ALERT") || !strings.Contains(listOut, "Overdue Recurring Task") {
		t.Fatalf("expected proactive alert banner in list_tasks, got: %s", listOut)
	}

	// 3. Call get_summary and check for proactive alert banner
	summaryOut := call(3, "get_summary", `{"project":"schedproj"}`)
	if !strings.Contains(summaryOut, "🚨 PROACTIVE ALERT") {
		t.Fatalf("expected proactive alert banner in get_summary, got: %s", summaryOut)
	}

	// 4. Call get_top_priorities and check for proactive alert banner
	prioritiesOut := call(4, "get_top_priorities", `{"project":"schedproj"}`)
	if !strings.Contains(prioritiesOut, "🚨 PROACTIVE ALERT") {
		t.Fatalf("expected proactive alert banner in get_top_priorities, got: %s", prioritiesOut)
	}

	// 5. Call get_overdue_tasks tool
	overdueOut := call(5, "get_overdue_tasks", `{"project":"schedproj"}`)
	if !strings.Contains(overdueOut, "Overdue Recurring Task") {
		t.Fatalf("expected overdue task in get_overdue_tasks, got: %s", overdueOut)
	}

	// 6. Test backlog://due-tasks resource
	resMsg := []byte(`{"jsonrpc":"2.0","id":6,"method":"resources/read","params":{"uri":"backlog://due-tasks"}}`)
	resResp := srv.HandleMessage(context.Background(), resMsg)
	resData, err := json.Marshal(resResp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(resData), "Overdue Recurring Task") {
		t.Fatalf("expected overdue task in backlog://due-tasks resource, got: %s", string(resData))
	}

	// 7. Update task via MCP (update due_at and clear recurrence)
	futureDue := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	updArgs := fmt.Sprintf(`{"project":"schedproj","task_id":"%s","due_at":"%s","clear_recurrence":true}`, task1.ID, futureDue)
	updOut := call(7, "update_task", updArgs)
	if !strings.Contains(updOut, "updated in 'schedproj'") {
		t.Fatalf("update_task failed: %s", updOut)
	}

	tasksAfterUpd, err := st.ListTasks("schedproj", model.TaskFilter{})
	if err != nil || len(tasksAfterUpd) == 0 {
		t.Fatalf("failed to list tasks: %v", err)
	}
	var updatedTask *model.Task
	for i := range tasksAfterUpd {
		if tasksAfterUpd[i].ID == task1.ID {
			updatedTask = &tasksAfterUpd[i]
		}
	}
	if updatedTask == nil {
		t.Fatalf("task %s not found", task1.ID)
	}
	if updatedTask.Recurrence != nil {
		t.Fatalf("expected recurrence to be cleared, got %+v", updatedTask.Recurrence)
	}

	// After updating to future, list_tasks should NO LONGER have overdue alert banner
	listOut2 := call(8, "list_tasks", `{"project":"schedproj"}`)
	if strings.Contains(listOut2, "🚨 PROACTIVE ALERT") {
		t.Fatalf("did not expect proactive alert banner after moving due date to future: %s", listOut2)
	}

	// 8. Test complete_task on a recurring task
	// First re-enable recurrence on task1
	updArgs2 := fmt.Sprintf(`{"project":"schedproj","task_id":"%s","recurrence":"daily"}`, task1.ID)
	call(9, "update_task", updArgs2)

	// Complete it
	compOut := call(10, "complete_task", fmt.Sprintf(`{"project":"schedproj","task_id":"%s","done":true,"resolution":"Commit: def456"}`, task1.ID))
	if !strings.Contains(compOut, "completed in 'schedproj'") {
		t.Fatalf("complete_task failed: %s", compOut)
	}

	// Check store has 2 tasks now: old completed one, and newly spawned occurrence
	allTasks, err := st.ListTasks("schedproj", model.TaskFilter{})
	if err != nil || len(allTasks) != 2 {
		t.Fatalf("expected 2 tasks after recurring completion, got %d (err: %v)", len(allTasks), err)
	}
}
