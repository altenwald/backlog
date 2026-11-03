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

func TestClickHandler(t *testing.T) {
	var clickedSlug, clickedTask string
	notify.SetClickHandler(func(slug, taskID string) {
		clickedSlug = slug
		clickedTask = taskID
	})

	notify.TriggerClick("myproj", "42")
	if clickedSlug != "myproj" || clickedTask != "42" {
		t.Fatalf("expected myproj/42, got %s/%s", clickedSlug, clickedTask)
	}

	// Test pending click when handler is nil
	notify.SetClickHandler(nil)
	notify.TriggerClick("deferred", "99")
	if clickedSlug == "deferred" {
		t.Fatal("should not have triggered yet")
	}

	notify.SetClickHandler(func(slug, taskID string) {
		clickedSlug = slug
		clickedTask = taskID
	})
	if clickedSlug != "deferred" || clickedTask != "99" {
		t.Fatalf("expected deferred/99, got %s/%s", clickedSlug, clickedTask)
	}
}
