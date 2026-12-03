//go:build !windows

package main

import (
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// claimInstance reports whether this run is the only bridge: it holds a lock
// on a file, one this machine's kernel drops when the process ends, even if it
// was killed. A stale file then holds nothing, and no pid decides what stops.
func claimInstance() bool {
	path := filepath.Join(os.TempDir(), "discord-mygo-music.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return true
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return false
	}
	// The lock ends with the process, so the descriptor is kept open for it.
	return true
}

// writePIDFile leaves this run's pid where anyone looking at the bridge can
// find it. It's a note, not the lock: the flock above is what keeps one run.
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

// notifySignals catches an interrupt and a request to stop.
func notifySignals(stop chan<- os.Signal) {
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
}
