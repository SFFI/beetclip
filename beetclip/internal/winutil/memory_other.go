//go:build !windows

package winutil

// ProcessMB is unsupported off Windows (always 0).
func ProcessMB() float64 { return 0 }
