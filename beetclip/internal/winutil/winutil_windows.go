//go:build windows

package winutil

import (
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	procGetForeground    = user32.NewProc("GetForegroundWindow")
	procGetClassName     = user32.NewProc("GetClassNameW")
	procGetGUIThreadInfo = user32.NewProc("GetGUIThreadInfo")
	procSetForeground    = user32.NewProc("SetForegroundWindow")
	procSendInput        = user32.NewProc("SendInput")
	procGetWindowThread  = user32.NewProc("GetWindowThreadProcessId")
)

const (
	inputKeyboard    = 1
	keyeventfKeyup   = 0x0002
	keyeventfUnicode = 0x0004
	vkControl        = 0x11
	vkLControl       = 0xA2
	vkRControl       = 0xA3
	vkLShift         = 0xA0
	vkRShift         = 0xA1
	vkV              = 0x56
)

type guithreadinfo struct {
	cbSize        uint32
	flags         uint32
	hwndActive    uintptr
	hwndFocus     uintptr
	hwndCapture   uintptr
	hwndMenuOwner uintptr
	hwndMoveSize  uintptr
	hwndCaret     uintptr
	rcCaret       [4]int32
}

type input struct {
	inputType uint32
	_         [4]byte
	ki        keyboardInput
	_         [8]byte
}

type keyboardInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// Foreground returns the current foreground window handle (0 if none).
func Foreground() uintptr {
	h, _, _ := procGetForeground.Call()
	return h
}

// IsEditFocused reports whether the given window's focused child looks like a
// text input (Edit / RichEdit / common browser/terminal edit hosts).
func IsEditFocused(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	tid, _, _ := procGetWindowThread.Call(hwnd, 0)
	if tid == 0 {
		return false
	}
	var info guithreadinfo
	info.cbSize = uint32(unsafe.Sizeof(info))
	r, _, _ := procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		return false
	}
	focus := info.hwndFocus
	if focus == 0 {
		focus = hwnd
	}
	return isEditClass(focus)
}

func isEditClass(hwnd uintptr) bool {
	var buf [256]uint16
	r, _, _ := procGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return false
	}
	name := syscall.UTF16ToString(buf[:r])
	l := strings.ToLower(name)
	switch {
	case strings.Contains(l, "edit"),
		strings.Contains(l, "richedit"),
		strings.Contains(l, "textbox"),
		strings.Contains(l, "chrome_widgetwin") && strings.Contains(l, "edit"):
		return true
	}
	// Chrome/Edge address bar etc. often use "Chrome_WidgetWin_1" with no
	// class name of Edit — also accept "ApplicationFrameWindow" children is
	// too broad; keep conservative list only.
	return l == "edit" || strings.HasPrefix(l, "richedit")
}

// Activate brings hwnd to the foreground and reports whether it is active.
func Activate(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	procSetForeground.Call(hwnd)
	fg, _, _ := procGetForeground.Call()
	return fg == hwnd
}

// IsPasteTarget reports whether hwnd accepts clipboard paste. Besides Win32
// edit controls, Qt-rendered windows (WeChat) and Chromium-rendered windows
// (QQ, VS Code and its variants) expose their whole window as the focused
// element instead of a child edit control.
func IsPasteTarget(hwnd uintptr) bool {
	if IsEditFocused(hwnd) {
		return true
	}
	if hwnd == 0 {
		return false
	}
	name := windowClassName(hwnd)
	return isQtWindowClass(name) || isChromiumPasteClass(name)
}

func windowClassName(hwnd uintptr) string {
	var buf [128]uint16
	r, _, _ := procGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:r])
}

func isQtWindowClass(name string) bool {
	return strings.HasPrefix(name, "Qt5") || strings.HasPrefix(name, "Qt6")
}

func isChromiumPasteClass(name string) bool {
	return strings.HasPrefix(name, "Chrome_WidgetWin_") || name == "Chrome_RenderWidgetHostHWND"
}

// PasteInto focuses hwnd and sends Ctrl+V. Best-effort.
func PasteInto(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	procSetForeground.Call(hwnd)
	// Small settle delay is caller's responsibility.
	var inputs [6]input
	// Ctrl down
	inputs[0] = input{inputType: inputKeyboard, ki: keyboardInput{wVk: vkControl, dwExtraInfo: pasteInjected}}
	// V down
	inputs[1] = input{inputType: inputKeyboard, ki: keyboardInput{wVk: vkV, dwExtraInfo: pasteInjected}}
	// V up
	inputs[2] = input{inputType: inputKeyboard, ki: keyboardInput{wVk: vkV, dwFlags: keyeventfKeyup, dwExtraInfo: pasteInjected}}
	// Ctrl up
	inputs[3] = input{inputType: inputKeyboard, ki: keyboardInput{wVk: vkControl, dwFlags: keyeventfKeyup, dwExtraInfo: pasteInjected}}
	n, _, _ := procSendInput.Call(4, uintptr(unsafe.Pointer(&inputs[0])), uintptr(unsafe.Sizeof(inputs[0])))
	return n >= 4
}
