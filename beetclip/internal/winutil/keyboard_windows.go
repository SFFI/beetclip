//go:build windows

package winutil

import (
	"log"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// KeyChord is a copy or paste shortcut pressed anywhere on the desktop.
type KeyChord uint8

const (
	ChordCopy KeyChord = iota + 1
	ChordPaste
)

const (
	whKeyboardLL = 13 // WH_KEYBOARD_LL
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105
	wmQuit       = 0x0012

	vkC = 0x43

	// pasteInjected marks the key events PasteInto sends so the watcher does
	// not mistake the app's own paste for the user's.
	pasteInjected = 0x62656574 // "beet"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")

	procSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostThreadMessageW  = user32.NewProc("PostThreadMessageW")
)

type kbdLLHookStruct struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
	private uint32
}

var (
	keyHookCh       chan KeyChord
	keyHookThreadID atomic.Uint32
	keyHookGuard    sync.Mutex
	keyHookRunning  bool

	// Touched only by the hook thread inside lowLevelKeyboardProc.
	hookCtrlDown bool
	hookCDown    bool
	hookVDown    bool
)

// WatchCopyPaste reports Ctrl+C and Ctrl+V pressed in any application through
// onCopy and onPaste. The events are delivered on a background goroutine. The
// returned function stops watching.
func WatchCopyPaste(onCopy, onPaste func()) func() {
	keyHookGuard.Lock()
	defer keyHookGuard.Unlock()
	if keyHookRunning {
		return func() {}
	}

	ch := make(chan KeyChord, 8)
	keyHookCh = ch
	go func() {
		for ev := range ch {
			switch ev {
			case ChordCopy:
				if onCopy != nil {
					onCopy()
				}
			case ChordPaste:
				if onPaste != nil {
					onPaste()
				}
			}
		}
	}()

	ready := make(chan bool, 1)
	go installKeyboardHook(ready)
	if !<-ready {
		return func() {}
	}
	keyHookRunning = true

	var once sync.Once
	return func() {
		once.Do(func() {
			if tid := keyHookThreadID.Load(); tid != 0 {
				procPostThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
			}
		})
	}
}

// installKeyboardHook runs a message loop on its own locked thread, as a
// low-level keyboard hook is called on the thread that installed it.
func installKeyboardHook(ready chan<- bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	tid, _, _ := procGetCurrentThreadID.Call()
	if tid == 0 {
		ready <- false
		return
	}
	keyHookThreadID.Store(uint32(tid))
	mod, _, _ := procGetModuleHandleW.Call(0)
	cb := syscall.NewCallback(lowLevelKeyboardProc)
	hook, _, hookErr := procSetWindowsHookExW.Call(whKeyboardLL, cb, mod, 0)
	if hook == 0 {
		log.Printf("winutil: keyboard hook failed: %v", hookErr)
		keyHookThreadID.Store(0)
		ready <- false
		return
	}
	ready <- true

	var m winMsg
	addr := uintptr(unsafe.Pointer(&m))
	for {
		r, _, _ := syscall.SyscallN(procGetMessageW.Addr(), addr, 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		syscall.SyscallN(procTranslateMessage.Addr(), addr)
		syscall.SyscallN(procDispatchMessageW.Addr(), addr)
	}
	procUnhookWindowsHookEx.Call(hook)
}

// ptrFromUintptr turns a pointer the OS passed as an integer back into a
// pointer, in the form go vet accepts.
func ptrFromUintptr(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func lowLevelKeyboardProc(nCode, wParam, lParam uintptr) uintptr {
	if nCode == 0 && lParam != 0 {
		kb := (*kbdLLHookStruct)(ptrFromUintptr(lParam))
		if kb.DwExtraInfo != pasteInjected {
			down := wParam == wmKeyDown || wParam == wmSysKeyDown
			up := wParam == wmKeyUp || wParam == wmSysKeyUp
			if down || up {
				switch kb.VkCode {
				case vkControl, vkLControl, vkRControl:
					hookCtrlDown = down
				case vkC:
					if down {
						if hookCtrlDown && !hookCDown {
							sendChord(ChordCopy)
						}
						hookCDown = true
					} else {
						hookCDown = false
					}
				case vkV:
					if down {
						if hookCtrlDown && !hookVDown {
							sendChord(ChordPaste)
						}
						hookVDown = true
					} else {
						hookVDown = false
					}
				}
			}
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, nCode, wParam, lParam)
	return r
}

func sendChord(ev KeyChord) {
	ch := keyHookCh
	if ch == nil {
		return
	}
	select {
	case ch <- ev:
	default:
	}
}
