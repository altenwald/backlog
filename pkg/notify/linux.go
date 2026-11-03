//go:build linux

package notify

import (
	"fmt"
	"os/exec"

	"github.com/altenwald/backlog/pkg/model"
)

func initPlatform() {}

func (n *defaultNotifier) NotifyHuman(projectSlug, projectName string, task model.Task) error {
	pName := projectName
	if pName == "" {
		pName = projectSlug
	}

	title := fmt.Sprintf("Backlog [%s]: #%s %s", pName, task.ID, task.Title)
	body := fmt.Sprintf("Prioridad: %s | Tamaño: %s", task.Tier.Label(), task.Size)
	if task.DueAt != nil {
		body += fmt.Sprintf(" | Vence: %s", task.DueAt.Format("15:04"))
	}

	// Try notify-send
	if path, err := exec.LookPath("notify-send"); err == nil {
		_ = exec.Command(path, "--urgency=critical", "-a", "Backlog", title, body).Run()
	}

	// Try playing sound
	for _, soundCmd := range [][]string{
		{"paplay", "/usr/share/sounds/freedesktop/stereo/complete.oga"},
		{"canberra-gtk-play", "-i", "message-new-instant"},
	} {
		if path, err := exec.LookPath(soundCmd[0]); err == nil {
			go func(p string, args []string) {
				_ = exec.Command(p, args...).Run()
			}(path, soundCmd[1:])
			break
		}
	}

	return nil
}
