package model

import (
	"encoding/json"
	"strings"
	"time"
)

type Size string

const (
	SizeXS Size = "XS"
	SizeS  Size = "S"
	SizeM  Size = "M"
	SizeL  Size = "L"
	SizeXL Size = "XL"
)

func (s Size) Weight() int {
	switch strings.ToUpper(string(s)) {
	case "XS":
		return 1
	case "S":
		return 2
	case "M":
		return 3
	case "L":
		return 4
	case "XL":
		return 5
	default:
		return 3
	}
}

type Tier int

const (
	Tier1 Tier = 1 // Blocker
	Tier2 Tier = 2 // Important
	Tier3 Tier = 3 // Visual debt
	Tier4 Tier = 4 // Internal
	Tier5 Tier = 5 // Future
)

func (t Tier) Label() string {
	switch t {
	case Tier1:
		return "Blocker (T1)"
	case Tier2:
		return "Important (T2)"
	case Tier3:
		return "Visual debt (T3)"
	case Tier4:
		return "Internal (T4)"
	case Tier5:
		return "Future (T5)"
	default:
		return "Visual debt (T3)"
	}
}

func (t Tier) ShortLabel() string {
	switch t {
	case Tier1:
		return "T1"
	case Tier2:
		return "T2"
	case Tier3:
		return "T3"
	case Tier4:
		return "T4"
	case Tier5:
		return "T5"
	default:
		return "T3"
	}
}

type Task struct {
	ID           string          `json:"id"`
	ParentID     string          `json:"parent_id,omitempty"`  // ID of parent task if this is a subtask
	DependsOn    []string        `json:"depends_on,omitempty"` // IDs of tasks this task depends on (blocked by)
	Title        string          `json:"title"`
	Description  string          `json:"description"`
	Size         Size            `json:"size"`
	Tier         Tier            `json:"tier"`
	Done         bool            `json:"done"`
	Deprecated   bool            `json:"deprecated,omitempty"`
	Assignee     string          `json:"assignee,omitempty"`   // e.g. "claude", "antigravity", "manuel"
	Resolution   string          `json:"resolution,omitempty"` // Summary of implementation details and resolution
	DueAt        *time.Time      `json:"due_at,omitempty"`
	Recurrence   *RecurrenceRule `json:"recurrence,omitempty"`
	RecurrenceID string          `json:"recurrence_id,omitempty"`
	InsertedAt   time.Time       `json:"inserted_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	TerminatedAt *time.Time      `json:"terminated_at,omitempty"`
}

// TaskUpdate contains editable fields. A nil Description or DependsOn leaves
// the stored value unchanged; an empty value explicitly clears it.
type TaskUpdate struct {
	ExpectedUpdatedAt *time.Time      `json:"expected_updated_at,omitempty"`
	Done              *bool           `json:"done,omitempty"`
	Deprecated        *bool           `json:"deprecated,omitempty"`
	ID                string          `json:"id"`
	Title             string          `json:"title,omitempty"`
	Description       *string         `json:"description,omitempty"`
	ParentID          string          `json:"parent_id,omitempty"`
	DependsOn         []string        `json:"depends_on,omitzero"`
	Size              Size            `json:"size,omitempty"`
	Tier              Tier            `json:"tier,omitempty"`
	Resolution        string          `json:"resolution,omitempty"`
	Assignee          string          `json:"assignee,omitempty"`
	DueAt             *time.Time      `json:"due_at,omitempty"`
	ClearDueAt        bool            `json:"clear_due_at,omitempty"`
	Recurrence        *RecurrenceRule `json:"recurrence,omitempty"`
	ClearRecurrence   bool            `json:"clear_recurrence,omitempty"`
}

// IsBlocked returns true if any dependency task is not completed.
func (t Task) IsBlocked(taskMap map[string]Task) bool {
	for _, depID := range t.DependsOn {
		if dep, exists := taskMap[depID]; exists && !dep.Done {
			return true
		}
	}
	return false
}

// BlockingTaskIDs returns IDs of incomplete tasks that are currently blocking this task.
func (t Task) BlockingTaskIDs(taskMap map[string]Task) []string {
	var blocking []string
	for _, depID := range t.DependsOn {
		if dep, exists := taskMap[depID]; exists && !dep.Done {
			blocking = append(blocking, depID)
		}
	}
	return blocking
}

func (t *Task) UnmarshalJSON(data []byte) error {
	type Alias Task
	aux := &struct {
		*Alias
		LegacyCreatedAt *time.Time `json:"created_at"`
		LegacyDoneAt    *time.Time `json:"done_at"`
	}{
		Alias: (*Alias)(t),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if t.InsertedAt.IsZero() && aux.LegacyCreatedAt != nil {
		t.InsertedAt = *aux.LegacyCreatedAt
	}
	if t.TerminatedAt == nil && aux.LegacyDoneAt != nil {
		t.TerminatedAt = aux.LegacyDoneAt
	}
	return nil
}

type Project struct {
	Machine      string        `json:"machine,omitempty"`
	RemoteID     string        `json:"remote_id,omitempty"`
	Disconnected bool          `json:"disconnected,omitempty"`
	Open         bool          `json:"open"`
	Slug         string        `json:"slug"` // e.g. "my-project"
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	Spec         []SpecSection `json:"spec,omitempty"` // Composite project definition & tickets reference, in sections
	Tasks        []Task        `json:"tasks"`
	InsertedAt   time.Time     `json:"inserted_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
}

type ProjectUpdate struct {
	Slug        *string `json:"slug,omitempty"`
	NewSlug     *string `json:"new_slug,omitempty"`
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
}

func (p *Project) UnmarshalJSON(data []byte) error {
	type Alias Project
	aux := &struct {
		*Alias
		LegacyCreatedAt     *time.Time `json:"created_at"`
		LegacySpecification string     `json:"specification"`
	}{
		Alias: (*Alias)(p),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if p.InsertedAt.IsZero() && aux.LegacyCreatedAt != nil {
		p.InsertedAt = *aux.LegacyCreatedAt
	}
	if len(p.Spec) == 0 && strings.TrimSpace(aux.LegacySpecification) != "" {
		p.Spec = SplitSpec(aux.LegacySpecification, p.UpdatedAt)
	} else {
		p.Spec = NormalizeSpec(p.Spec, p.UpdatedAt)
	}
	return nil
}

type TaskFilter struct {
	Tier          *Tier      `json:"tier,omitempty"`
	ParentID      *string    `json:"parent_id,omitempty"`
	DependsOn     *string    `json:"depends_on,omitempty"`
	Blocked       *bool      `json:"blocked,omitempty"`
	Size          *Size      `json:"size,omitempty"`
	Done          *bool      `json:"done,omitempty"`
	Deprecated    *bool      `json:"deprecated,omitempty"`
	Assignee      *string    `json:"assignee,omitempty"`
	Search        string     `json:"search,omitempty"`
	DueBefore     *time.Time `json:"due_before,omitempty"`
	DueAfter      *time.Time `json:"due_after,omitempty"`
	HasRecurrence *bool      `json:"has_recurrence,omitempty"`
	RecurrenceID  *string    `json:"recurrence_id,omitempty"`
}

type Summary struct {
	ProjectSlug     string       `json:"project_slug"`
	ProjectName     string       `json:"project_name"`
	TotalTasks      int          `json:"total_tasks"`
	OpenTasks       int          `json:"open_tasks"`
	CompletedTasks  int          `json:"completed_tasks"`
	SizeCounts      map[Size]int `json:"size_counts"`       // Total tasks by size
	OpenSizeCounts  map[Size]int `json:"open_size_counts"`  // Open tasks by size
	TierCounts      map[Tier]int `json:"tier_counts"`       // Open tasks by tier
	TotalTierCounts map[Tier]int `json:"total_tier_counts"` // Total tasks by tier
}
