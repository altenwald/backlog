//go:build darwin && cgo

package trayquota

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
void backlogInstallQuotaMenu(void);
*/
import "C"
import "sync"

var once sync.Once

func Install() { once.Do(func() { C.backlogInstallQuotaMenu() }) }
