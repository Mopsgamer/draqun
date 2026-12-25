//go:build unix

package internal

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// processAlive reports whether pid is a running, non-zombie process.
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	if err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	// On Linux a zombie still responds to signal 0; inspect /proc when available.
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err == nil {
		// Format: "pid (comm) state ..."; comm may contain spaces or parentheses.
		if idx := strings.LastIndexByte(string(stat), ')'); idx >= 0 && idx+2 < len(stat) {
			if stat[idx+2] == 'Z' {
				return false
			}
		}
	}
	return true
}
