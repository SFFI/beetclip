//go:build windows

package winutil

import (
	"syscall"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	psapi    = syscall.NewLazyDLL("psapi.dll")

	procGetCurrentProcess    = kernel32.NewProc("GetCurrentProcess")
	procGetProcessMemoryInfo = psapi.NewProc("GetProcessMemoryInfo")
)

type processMemoryCounters struct {
	cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uint64
	WorkingSetSize             uint64
	QuotaPeakPagedPoolUsage    uint64
	QuotaPagedPoolUsage        uint64
	QuotaPeakNonPagedPoolUsage uint64
	QuotaNonPagedPoolUsage     uint64
	PagefileUsage              uint64
	PeakPagefileUsage          uint64
}

// ProcessMB returns this process's working set in megabytes (Task Manager style).
func ProcessMB() float64 {
	h, _, _ := procGetCurrentProcess.Call()
	var m processMemoryCounters
	m.cb = uint32(unsafe.Sizeof(m))
	ok, _, _ := procGetProcessMemoryInfo.Call(h, uintptr(unsafe.Pointer(&m)), uintptr(m.cb))
	if ok == 0 {
		return 0
	}
	return float64(m.WorkingSetSize) / (1024 * 1024)
}
