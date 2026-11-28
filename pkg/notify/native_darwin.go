//go:build darwin

package notify

import (
	"errors"
	"fmt"
	"log"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/go-webgpu/goffi/ffi"
	"github.com/go-webgpu/goffi/types"
)

var nativeNotifications struct {
	once                            sync.Once
	objc, system                    unsafe.Pointer
	center, delegate, deliveryBlock uintptr
	authorized                      atomic.Bool
	ready                           chan struct{}
}

// nativeCall uses scalar pointer/integer arguments only. All retained objects
// and blocks live in Cocoa/native memory, never in Go's collectible heap.
func nativeCall(fn uintptr, args ...uintptr) uintptr {
	argv := make([]unsafe.Pointer, len(args))
	kinds := make([]*types.TypeDescriptor, len(args))
	for i := range args {
		argv[i] = unsafe.Pointer(&args[i])
		kinds[i] = types.UInt64TypeDescriptor
	}
	cif := new(types.CallInterface)
	if err := ffi.PrepareCallInterface(cif, types.DefaultCall, types.UInt64TypeDescriptor, kinds); err != nil {
		panic(err)
	}
	var result uintptr
	if _, err := ffi.CallFunction(cif, nativePointer(fn), unsafe.Pointer(&result), argv); err != nil {
		panic(err)
	}
	runtime.KeepAlive(args)
	return result
}
func nativeSymbol(lib unsafe.Pointer, name string) uintptr {
	p, err := ffi.GetSymbol(lib, name)
	if err != nil {
		panic(err)
	}
	return uintptr(p)
}
func nativeCString(s string, fn func(uintptr) uintptr) uintptr {
	data := append([]byte(s), 0)
	v := fn(uintptr(unsafe.Pointer(&data[0])))
	runtime.KeepAlive(data)
	return v
}
func nativeSelector(name string) uintptr {
	return nativeCString(name, func(p uintptr) uintptr {
		return nativeCall(nativeSymbol(nativeNotifications.objc, "sel_registerName"), p)
	})
}
func nativeClass(name string) uintptr {
	return nativeCString(name, func(p uintptr) uintptr { return nativeCall(nativeSymbol(nativeNotifications.objc, "objc_getClass"), p) })
}
func nativeSend(obj uintptr, sel string, args ...uintptr) uintptr {
	return nativeCall(nativeSymbol(nativeNotifications.objc, "objc_msgSend"), append([]uintptr{obj, nativeSelector(sel)}, args...)...)
}
func nativeString(s string) uintptr {
	return nativeCString(s, func(p uintptr) uintptr { return nativeSend(nativeClass("NSString"), "stringWithUTF8String:", p) })
}
func nativeGoString(s uintptr) string {
	addr := nativeSend(s, "UTF8String")
	if addr == 0 {
		return ""
	}
	p := nativePointer(addr)
	out := []byte{}
	for i := 0; i < 16384; i++ {
		c := *(*byte)(unsafe.Add(p, i))
		if c == 0 {
			break
		}
		out = append(out, c)
	}
	return string(out)
}
func nativePointer(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }
func nativeAlloc(size uintptr) uintptr {
	p := nativeCall(nativeSymbol(nativeNotifications.system, "calloc"), 1, size)
	if p == 0 {
		panic("native notification allocation failed")
	}
	return p
}

// Apple Block ABI: https://clang.llvm.org/docs/Block-ABI-Apple.html
// These two callbacks have process lifetime, so global blocks can be safely
// retained by UserNotifications after the initiating Go call returns.
type notificationBlock struct {
	isa                uintptr
	flags, reserved    uint32
	invoke, descriptor uintptr
}
type notificationBlockDescriptor struct{ reserved, size, signature uintptr }

func nativeBlock(fn any, signature string) uintptr {
	sig := nativeAlloc(uintptr(len(signature) + 1))
	copy(unsafe.Slice((*byte)(nativePointer(sig)), len(signature)+1), signature)
	desc := nativeAlloc(unsafe.Sizeof(notificationBlockDescriptor{}))
	*(*notificationBlockDescriptor)(nativePointer(desc)) = notificationBlockDescriptor{size: unsafe.Sizeof(notificationBlock{}), signature: sig}
	block := nativeAlloc(unsafe.Sizeof(notificationBlock{}))
	*(*notificationBlock)(nativePointer(block)) = notificationBlock{isa: nativeSymbol(nativeNotifications.system, "_NSConcreteGlobalBlock"), flags: (1 << 28) | (1 << 30), invoke: ffi.NewCallback(fn), descriptor: desc}
	return block
}
func invokeNotificationBlock(block uintptr, args ...uintptr) {
	if block == 0 {
		return
	}
	b := (*notificationBlock)(nativePointer(block))
	nativeCall(b.invoke, append([]uintptr{block}, args...)...)
}
func nativeMethod(class uintptr, name string, fn any, encoding string) {
	nativeCString(encoding, func(p uintptr) uintptr {
		return nativeCall(nativeSymbol(nativeNotifications.objc, "class_addMethod"), class, nativeSelector(name), ffi.NewCallback(fn), p)
	})
}
func initPlatform() {
	nativeNotifications.once.Do(func() {
		var err error
		nativeNotifications.ready = make(chan struct{})
		nativeNotifications.objc, err = ffi.LoadLibrary("/usr/lib/libobjc.A.dylib")
		if err != nil {
			return
		}
		nativeNotifications.system, err = ffi.LoadLibrary("/usr/lib/libSystem.B.dylib")
		if err != nil {
			return
		}
		for _, framework := range []string{"Foundation", "UserNotifications"} {
			if _, err = ffi.LoadLibrary("/System/Library/Frameworks/" + framework + ".framework/" + framework); err != nil {
				return
			}
		}
		pool := nativeSend(nativeClass("NSAutoreleasePool"), "new")
		defer nativeSend(pool, "drain")
		bundle := nativeSend(nativeClass("NSBundle"), "mainBundle")
		if nativeSend(bundle, "bundleIdentifier") == 0 {
			return
		} // Standalone CLI fallback.
		class := nativeCString("BacklogGoNotificationDelegate", func(p uintptr) uintptr {
			return nativeCall(nativeSymbol(nativeNotifications.objc, "objc_allocateClassPair"), nativeClass("NSObject"), p, 0)
		})
		if class == 0 {
			return
		}
		nativeMethod(class, "userNotificationCenter:willPresentNotification:withCompletionHandler:", func(_ uintptr, _ uintptr, _ uintptr, _ uintptr, completion uintptr) {
			invokeNotificationBlock(completion, 26) // banner, notification list and sound
		}, "v@:@@@?")
		nativeMethod(class, "userNotificationCenter:didReceiveNotificationResponse:withCompletionHandler:", func(_ uintptr, _ uintptr, _ uintptr, response uintptr, completion uintptr) {
			content := nativeSend(nativeSend(nativeSend(response, "notification"), "request"), "content")
			info := nativeSend(content, "userInfo")
			slug := nativeGoString(nativeSend(info, "objectForKey:", nativeString("project_slug")))
			task := nativeGoString(nativeSend(info, "objectForKey:", nativeString("task_id")))
			// Complete promptly; UI navigation is queued by the registered click handler.
			invokeNotificationBlock(completion)
			if slug == "" && strings.HasPrefix(task, "test-") {
				TriggerClick("", "")
			} else if slug != "" && task != "" {
				TriggerClick(slug, task)
			}
		}, "v@:@@@?")
		nativeCall(nativeSymbol(nativeNotifications.objc, "objc_registerClassPair"), class)
		nativeNotifications.delegate = nativeSend(nativeSend(class, "alloc"), "init")
		nativeNotifications.center = nativeSend(nativeClass("UNUserNotificationCenter"), "currentNotificationCenter")
		nativeSend(nativeNotifications.center, "setDelegate:", nativeNotifications.delegate)
		nativeNotifications.deliveryBlock = nativeBlock(func(_ uintptr, err uintptr) {
			if err != 0 {
				log.Printf("[Backlog] Native notification: %s", nativeGoString(nativeSend(err, "localizedDescription")))
			}
		}, "v@?@")
		auth := nativeBlock(func(_ uintptr, granted uintptr, err uintptr) {
			nativeNotifications.authorized.Store(granted != 0 && err == 0)
			close(nativeNotifications.ready)
		}, "v@?B@")
		nativeSend(nativeNotifications.center, "requestAuthorizationWithOptions:completionHandler:", 7, auth)
	})
}
func sendNativeNotification(title, subtitle, body, slug, task string) error {
	select {
	case <-nativeNotifications.ready:
	case <-time.After(30 * time.Second):
		return errors.New("notification authorization pending")
	}
	if !nativeNotifications.authorized.Load() {
		return errors.New("Backlog notifications are not authorized")
	}
	pool := nativeSend(nativeClass("NSAutoreleasePool"), "new")
	defer nativeSend(pool, "drain")
	content := nativeSend(nativeSend(nativeClass("UNMutableNotificationContent"), "alloc"), "init")
	defer nativeSend(content, "release")
	nativeSend(content, "setTitle:", nativeString(title))
	nativeSend(content, "setSubtitle:", nativeString(subtitle))
	nativeSend(content, "setBody:", nativeString(body))
	nativeSend(content, "setSound:", nativeSend(nativeClass("UNNotificationSound"), "defaultSound"))
	info := nativeSend(nativeClass("NSMutableDictionary"), "dictionary")
	nativeSend(info, "setObject:forKey:", nativeString(slug), nativeString("project_slug"))
	nativeSend(info, "setObject:forKey:", nativeString(task), nativeString("task_id"))
	nativeSend(content, "setUserInfo:", info)
	request := nativeSend(nativeClass("UNNotificationRequest"), "requestWithIdentifier:content:trigger:", nativeString(fmt.Sprintf("backlog-%s-%s", slug, task)), content, 0)
	nativeSend(nativeNotifications.center, "addNotificationRequest:withCompletionHandler:", request, nativeNotifications.deliveryBlock)
	return nil
}
