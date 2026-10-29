package notify

import (
	"strings"

	"github.com/altenwald/backlog/pkg/model"
)

type Notifier interface {
	NotifyHuman(projectSlug, projectName string, task model.Task) error
}

type defaultNotifier struct{}

// New returns the platform-specific default notifier.
func New() Notifier {
	return &defaultNotifier{}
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
