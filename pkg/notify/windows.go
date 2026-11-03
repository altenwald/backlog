//go:build windows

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

	title := fmt.Sprintf("Backlog: %s", pName)
	body := fmt.Sprintf("#%s %s", task.ID, task.Title)

	// Play exclamation sound and show balloon/toast via PowerShell
	ps := fmt.Sprintf(`
[System.Media.SystemSounds]::Exclamation.Play()
Add-Type -AssemblyName System.Windows.Forms
$balloon = New-Object System.Windows.Forms.NotifyIcon
$balloon.Icon = [System.Drawing.SystemIcons]::Information
$balloon.BalloonTipTitle = "%s"
$balloon.BalloonTipText = "%s"
$balloon.Visible = $True
$balloon.ShowBalloonTip(5000)
Start-Sleep -Seconds 1
$balloon.Dispose()
`, title, body)

	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)
	return cmd.Run()
}
