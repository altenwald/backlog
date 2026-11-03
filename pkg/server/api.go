package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/altenwald/backlog/pkg/model"
	"github.com/altenwald/backlog/pkg/store"
	"github.com/go-chi/chi/v5"
)

type APIHandler struct {
	store store.Backend
}

func NewAPIHandler(st store.Backend) *APIHandler {
	return &APIHandler{store: st}
}

func (h *APIHandler) RegisterRoutes(r chi.Router) {
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		jsonResponse(w, http.StatusOK, map[string]any{
			"status": "ok",
		})
	})
	r.Route("/api", func(r chi.Router) {
		r.Get("/projects", h.listProjects)
		r.Post("/projects", h.createProject)

		r.Route("/projects/{slug}", func(r chi.Router) {
			r.Get("/", h.getProject)
			r.Put("/", h.updateProject)
			r.Patch("/", h.updateProject)
			r.Get("/summary", h.getSummary)
			r.Get("/top", h.getTopPriorities)
			r.Get("/tasks", h.listTasks)
			r.Post("/tasks", h.createTask)
			r.Get("/tasks/{id}", h.getTask)
			r.Put("/tasks/{id}", h.updateTask)
			r.Post("/tasks/{id}/done", h.completeTask)
			r.Post("/tasks/{id}/deprecate", h.deprecateTask)
			r.Post("/tasks/{id}/assign", h.assignTask)
			r.Delete("/tasks/{id}", h.deleteTask)
			r.Delete("/", h.deleteProject)
			r.Get("/spec", h.getProjectSpec)
			r.Put("/spec", h.updateProjectSpec)
			r.Get("/spec/sections", h.listSpecSections)
			r.Post("/spec/sections", h.addSpecSection)
			r.Get("/spec/sections/{id}", h.getSpecSection)
			r.Patch("/spec/sections/{id}", h.updateSpecSection)
			r.Delete("/spec/sections/{id}", h.deleteSpecSection)
			r.Post("/spec/sections/{id}/move", h.moveSpecSection)
		})

		// Settings
		r.Get("/settings", h.getSettings)
		r.Put("/settings", h.updateSettings)
	})
}

func jsonResponse(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func errorResponse(w http.ResponseWriter, status int, message string) {
	jsonResponse(w, status, map[string]string{"error": message})
}

func (h *APIHandler) listProjects(w http.ResponseWriter, r *http.Request) {
	projects := h.store.ListProjects()

	type ProjectResp struct {
		Slug        string         `json:"slug"`
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Summary     *model.Summary `json:"summary"`
	}

	var list []ProjectResp
	for _, p := range projects {
		sum, _ := h.store.GetSummary(p.Slug)
		list = append(list, ProjectResp{
			Slug:        p.Slug,
			Name:        p.Name,
			Description: p.Description,
			Summary:     sum,
		})
	}
	jsonResponse(w, http.StatusOK, list)
}

func (h *APIHandler) createProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		errorResponse(w, http.StatusBadRequest, "invalid json body")
		return
	}

	p, err := h.store.CreateProject(body.Slug, body.Name, body.Description)
	if err != nil {
		errorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusCreated, p)
}

func (h *APIHandler) getProject(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	p, err := h.store.GetProject(slug)
	if err != nil {
		errorResponse(w, http.StatusNotFound, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, p)
}

func (h *APIHandler) updateProject(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	var upd model.ProjectUpdate
	if err := json.NewDecoder(r.Body).Decode(&upd); err != nil {
		errorResponse(w, http.StatusBadRequest, "invalid json body")
		return
	}
	p, err := h.store.UpdateProject(slug, upd)
	if err != nil {
		errorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, p)
}

func (h *APIHandler) deleteProject(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if err := h.store.DeleteProject(slug); err != nil {
		errorResponse(w, http.StatusNotFound, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "project deleted", "slug": slug})
}

func (h *APIHandler) getSummary(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	sum, err := h.store.GetSummary(slug)
	if err != nil {
		errorResponse(w, http.StatusNotFound, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, sum)
}

func (h *APIHandler) getTopPriorities(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	limit := 5
	if l := r.URL.Query().Get("limit"); l != "" {
		if val, err := strconv.Atoi(l); err == nil && val > 0 {
			limit = val
		}
	}
	tasks, err := h.store.GetTopPriorities(slug, limit)
	if err != nil {
		errorResponse(w, http.StatusNotFound, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, tasks)
}

func (h *APIHandler) listTasks(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	q := r.URL.Query()

	filter := model.TaskFilter{
		Search: q.Get("search"),
	}

	if tStr := q.Get("tier"); tStr != "" {
		if val, err := strconv.Atoi(tStr); err == nil && val >= 1 && val <= 5 {
			tier := model.Tier(val)
			filter.Tier = &tier
		}
	}
	if pStr := q.Get("parent_id"); pStr != "" {
		filter.ParentID = &pStr
	} else if pStr := q.Get("parent"); pStr != "" {
		filter.ParentID = &pStr
	}
	if depStr := q.Get("depends_on"); depStr != "" {
		filter.DependsOn = &depStr
	} else if depStr := q.Get("depends"); depStr != "" {
		filter.DependsOn = &depStr
	}
	if bStr := q.Get("blocked"); bStr != "" {
		blocked := strings.EqualFold(bStr, "true") || bStr == "1"
		filter.Blocked = &blocked
	}
	if sStr := q.Get("size"); sStr != "" {
		size := model.Size(strings.ToUpper(sStr))
		filter.Size = &size
	}
	if dStr := q.Get("done"); dStr != "" {
		done := strings.EqualFold(dStr, "true") || dStr == "1"
		filter.Done = &done
	}
	if aStr := q.Get("assignee"); aStr != "" {
		filter.Assignee = &aStr
	}
	if dbStr := q.Get("due_before"); dbStr != "" {
		if t, err := time.Parse(time.RFC3339Nano, dbStr); err == nil {
			filter.DueBefore = &t
		} else if t, err := time.Parse(time.RFC3339, dbStr); err == nil {
			filter.DueBefore = &t
		}
	}
	if daStr := q.Get("due_after"); daStr != "" {
		if t, err := time.Parse(time.RFC3339Nano, daStr); err == nil {
			filter.DueAfter = &t
		} else if t, err := time.Parse(time.RFC3339, daStr); err == nil {
			filter.DueAfter = &t
		}
	}
	if hrStr := q.Get("has_recurrence"); hrStr != "" {
		hr := strings.EqualFold(hrStr, "true") || hrStr == "1"
		filter.HasRecurrence = &hr
	}
	if recID := q.Get("recurrence_id"); recID != "" {
		filter.RecurrenceID = &recID
	}

	tasks, err := h.store.ListTasks(slug, filter)
	if err != nil {
		errorResponse(w, http.StatusNotFound, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, tasks)
}

func (h *APIHandler) createTask(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	var task model.Task
	if err := json.NewDecoder(r.Body).Decode(&task); err != nil {
		errorResponse(w, http.StatusBadRequest, "invalid json body")
		return
	}

	created, err := h.store.AddTask(slug, task)
	if err != nil {
		errorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusCreated, created)
}

func (h *APIHandler) getTask(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	id := chi.URLParam(r, "id")

	tasks, err := h.store.ListTasks(slug, model.TaskFilter{})
	if err != nil {
		errorResponse(w, http.StatusNotFound, err.Error())
		return
	}

	for _, t := range tasks {
		if t.ID == id {
			jsonResponse(w, http.StatusOK, t)
			return
		}
	}
	errorResponse(w, http.StatusNotFound, "task not found")
}

func (h *APIHandler) updateTask(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	id := chi.URLParam(r, "id")

	var task model.TaskUpdate
	if err := json.NewDecoder(r.Body).Decode(&task); err != nil {
		errorResponse(w, http.StatusBadRequest, "invalid json body")
		return
	}
	task.ID = id

	updated, err := h.store.UpdateTask(slug, task)
	if err != nil {
		errorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, updated)
}

func (h *APIHandler) completeTask(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	id := chi.URLParam(r, "id")

	var body struct {
		Done       *bool  `json:"done"`
		Resolution string `json:"resolution"`
	}
	done := true
	resolution := ""
	if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
		if body.Done != nil {
			done = *body.Done
		}
		resolution = body.Resolution
	}

	updated, err := h.store.CompleteTask(slug, id, done, resolution)
	if err != nil {
		errorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, updated)
}

func (h *APIHandler) assignTask(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	id := chi.URLParam(r, "id")

	var body struct {
		Assignee string `json:"assignee"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	updated, err := h.store.AssignTask(slug, id, body.Assignee)
	if err != nil {
		errorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, updated)
}

func (h *APIHandler) deleteTask(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	id := chi.URLParam(r, "id")

	if err := h.store.DeleteTask(slug, id); err != nil {
		errorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "task deleted"})
}

type settingsPayload struct {
	MCPUserInstructions string `json:"mcp_user_instructions"`
}

func (h *APIHandler) getSettings(w http.ResponseWriter, r *http.Request) {
	jsonResponse(w, http.StatusOK, settingsPayload{
		MCPUserInstructions: h.store.GetMCPUserInstructions(),
	})
}

func (h *APIHandler) updateSettings(w http.ResponseWriter, r *http.Request) {
	var body settingsPayload
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		errorResponse(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := h.store.SaveMCPUserInstructions(body.MCPUserInstructions); err != nil {
		errorResponse(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, settingsPayload{
		MCPUserInstructions: h.store.GetMCPUserInstructions(),
	})
}

type deprecateTaskRequest struct {
	Deprecated *bool `json:"deprecated"`
}

func (h *APIHandler) deprecateTask(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	id := chi.URLParam(r, "id")

	deprecated := true
	var body deprecateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err == nil && body.Deprecated != nil {
		deprecated = *body.Deprecated
	}

	task, err := h.store.DeprecateTask(slug, id, deprecated)
	if err != nil {
		errorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, task)
}

type projectSpecPayload struct {
	Specification string `json:"specification"`
}

func (h *APIHandler) getProjectSpec(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	spec, err := h.store.GetProjectSpecification(slug)
	if err != nil {
		errorResponse(w, http.StatusNotFound, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, projectSpecPayload{Specification: spec})
}

func (h *APIHandler) updateProjectSpec(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	var body projectSpecPayload
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		errorResponse(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := h.store.UpdateProjectSpecification(slug, body.Specification); err != nil {
		errorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, projectSpecPayload{Specification: body.Specification})
}
