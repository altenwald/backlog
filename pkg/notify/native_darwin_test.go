//go:build darwin

package notify

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestNativeNotificationBlockSurvivesReturnAndGC(t *testing.T) {
	initPlatform()
	if nativeNotifications.system == nil {
		t.Fatal("native runtime unavailable")
	}
	var received uintptr
	block := nativeBlock(func(_ uintptr, value uintptr) { received = value }, "v@?Q")
	copied := nativeSend(block, "copy")
	runtime.GC()
	invokeNotificationBlock(copied, 18)
	nativeSend(copied, "release")
	if received != 18 {
		t.Fatalf("completion received %d", received)
	}
	if unsafe.Sizeof(notificationBlock{}) != 32 || unsafe.Offsetof(notificationBlock{}.invoke) != 16 {
		t.Fatal("incorrect Apple block ABI layout")
	}
}
func TestNativeNotificationStringsPreserveUnicode(t *testing.T) {
	initPlatform()
	pool := nativeSend(nativeClass("NSAutoreleasePool"), "new")
	defer nativeSend(pool, "drain")
	text := "Backlog: reunión — revisión 📝\nTarea #42"
	obj := nativeSend(nativeString(text), "retain")
	defer nativeSend(obj, "release")
	runtime.GC()
	if got := nativeGoString(obj); got != text {
		t.Fatalf("message changed: %q", got)
	}
}
