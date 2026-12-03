//go:build windows

package main

import (
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// instanceMutex keeps one bridge per machine. The kernel drops it when the
// process ends, even if it was killed, so a stale run can't block the next
// one and no pid file decides what gets stopped.
const instanceMutex = `Local\discord-mygo-music-bridge`

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW = kernel32.NewProc("CreateMutexW")
)

// claimInstance reports whether this run is the only bridge, and is false when
// another one holds the mutex.
func claimInstance() bool {
	name, err := syscall.UTF16PtrFromString(instanceMutex)
	if err != nil {
		return true
	}
	handle, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if handle == 0 {
		return true
	}
	return callErr != syscall.ERROR_ALREADY_EXISTS
}

// writePIDFile leaves this run's pid where anyone looking at the bridge can
// find it. It's a note, not the lock: the mutex above is what keeps one run.
func writePIDFile() (string, error) {
	path := filepath.Join(os.TempDir(), "discord-mygo-music.pid")
	return path, os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644)
}

// readPIDFile answers the pid the last run left, or 0 if there's none to read.
func readPIDFile() int {
	path := filepath.Join(os.TempDir(), "discord-mygo-music.pid")
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0
	}
	return pid
}

func removePIDFile(path string) {
	if path != "" {
		os.Remove(path)
	}
}

// notifySignals catches Ctrl+C and a console closing.
func notifySignals(stop chan<- os.Signal) {
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
}
