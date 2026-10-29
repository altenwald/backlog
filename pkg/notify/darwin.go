//go:build darwin

package notify

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/altenwald/backlog/pkg/model"
)

func (n *defaultNotifier) NotifyHuman(projectSlug, projectName string, task model.Task) error {
	pName := projectName
	if pName == "" {
		pName = projectSlug
	}

	title := fmt.Sprintf("Backlog: %s", pName)
	subtitle := fmt.Sprintf("#%s [%s]", task.ID, task.Tier.ShortLabel())
	message := task.Title
	if task.DueAt != nil {
		message = fmt.Sprintf("%s (vence: %s)", task.Title, task.DueAt.Format("15:04"))
	}

	script := fmt.Sprintf(
		`display notification "%s" with title "%s" subtitle "%s" sound name "Ping"`,
		escapeAppleScript(message),
		escapeAppleScript(title),
		escapeAppleScript(subtitle),
	)

	// Run osascript for notification banner with sound
	cmd := exec.Command("osascript", "-e", script)
	err := cmd.Run()

	// Play audible chime in background so it sounds even if banner is queued or suppressed by DND
	go func() {
		_ = exec.Command("afplay", "/System/Library/Sounds/Ping.aiff").Run()
	}()

	return err
}

func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	return s
}
