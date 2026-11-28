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

	if nativeNotifications.center != 0 {
		return sendNativeNotification(title, subtitle, message, projectSlug, task.ID)
	}
	return fallbackNotify(title, subtitle, message)
}

func fallbackNotify(title, subtitle, message string) error {
	script := fmt.Sprintf(
		`display notification "%s" with title "%s" subtitle "%s" sound name "Ping"`,
		escapeAppleScript(message),
		escapeAppleScript(title),
		escapeAppleScript(subtitle),
	)

	cmd := exec.Command("osascript", "-e", script)
	err := cmd.Run()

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
