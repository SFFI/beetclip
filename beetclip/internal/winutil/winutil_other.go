//go:build !windows

package winutil

// Foreground returns 0 on non-Windows.
func Foreground() uintptr { return 0 }

// IsEditFocused is always false off Windows.
func IsEditFocused(hwnd uintptr) bool { return false }

// PasteInto is a no-op off Windows.
func PasteInto(hwnd uintptr) bool { return false }
