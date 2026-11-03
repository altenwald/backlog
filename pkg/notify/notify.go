package notify

import (
	"strings"
	"sync"

	"github.com/altenwald/backlog/pkg/model"
)

type Notifier interface {
	NotifyHuman(projectSlug, projectName string, task model.Task) error
}

type defaultNotifier struct{}

// New returns the platform-specific default notifier.
func New() Notifier {
	initPlatform()
	return &defaultNotifier{}
}

var (
	clickMu      sync.RWMutex
	clickHandler func(projectSlug, taskID string)
	pendingClick *struct{ slug, taskID string }
)

// SetClickHandler registers the callback invoked when a user clicks a notification.
func SetClickHandler(fn func(projectSlug, taskID string)) {
	clickMu.Lock()
	clickHandler = fn
	pending := pendingClick
	pendingClick = nil
	clickMu.Unlock()

	if fn != nil && pending != nil {
		fn(pending.slug, pending.taskID)
	}
}

// TriggerClick triggers the notification click handler for a project task.
func TriggerClick(slug, taskID string) {
	clickMu.Lock()
	fn := clickHandler
	if fn == nil {
		pendingClick = &struct{ slug, taskID string }{slug: slug, taskID: taskID}
	}
	clickMu.Unlock()

	if fn != nil {
		fn(slug, taskID)
	}
}

// IsAI returns true if the assignee represents an automated agent/AI rather than a human.
func IsAI(assignee string) bool {
	a := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(assignee, "@")))
	switch a {
	case "claude", "antigravity", "codex", "cursor", "gemini", "agent", "ai", "bot", "llm":
		return true
	default:
		return false
	}
}
