package notify_test

import (
	"testing"

	"github.com/altenwald/backlog/pkg/notify"
)

func TestIsAI(t *testing.T) {
	aiHandles := []string{"claude", "antigravity", "codex", "cursor", "gemini", "agent", "@ai", "BOT", "LLM"}
	for _, h := range aiHandles {
		if !notify.IsAI(h) {
			t.Fatalf("expected %q to be identified as AI", h)
		}
	}

	humanHandles := []string{"manuel", "alice", "bob", "developer", "john_doe", ""}
	for _, h := range humanHandles {
		if notify.IsAI(h) {
			t.Fatalf("expected %q to NOT be identified as AI", h)
		}
	}
}
