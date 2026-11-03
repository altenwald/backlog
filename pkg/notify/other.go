//go:build !darwin && !linux && !windows

package notify

import (
	"fmt"
	"os"

	"github.com/altenwald/backlog/pkg/model"
)

func initPlatform() {}

func (n *defaultNotifier) NotifyHuman(projectSlug, projectName string, task model.Task) error {
	// Ring terminal bell
	fmt.Fprintf(os.Stderr, "\a[BACKLOG DUE] Project %s: #%s %s\n", projectSlug, task.ID, task.Title)
	return nil
}
