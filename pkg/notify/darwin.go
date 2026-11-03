//go:build darwin && cgo

package notify

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework UserNotifications -framework Cocoa
#include <stdbool.h>
#include <stdlib.h>

void backlogInitNotifications(void);
bool backlogSendNativeNotification(const char *cTitle, const char *cSubtitle, const char *cBody, const char *cProjectSlug, const char *cTaskID);
*/
import "C"

import (
	"fmt"
	"os/exec"
	"strings"
	"unsafe"

	"github.com/altenwald/backlog/pkg/model"
)

func initPlatform() {
	C.backlogInitNotifications()
}

//export backlogOnNotificationClick
func backlogOnNotificationClick(cSlug, cTaskID *C.char) {
	slug := C.GoString(cSlug)
	taskID := C.GoString(cTaskID)
	TriggerClick(slug, taskID)
}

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

	cTitle := C.CString(title)
	defer C.free(unsafe.Pointer(cTitle))
	cSubtitle := C.CString(subtitle)
	defer C.free(unsafe.Pointer(cSubtitle))
	cMessage := C.CString(message)
	defer C.free(unsafe.Pointer(cMessage))
	cSlug := C.CString(projectSlug)
	defer C.free(unsafe.Pointer(cSlug))
	cTaskID := C.CString(task.ID)
	defer C.free(unsafe.Pointer(cTaskID))

	if bool(C.backlogSendNativeNotification(cTitle, cSubtitle, cMessage, cSlug, cTaskID)) {
		return nil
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
