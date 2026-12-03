//go:build windows && (amd64 || 386)

package ipc

import (
	"io"
	"time"

	"gopkg.in/natefinch/npipe.v2"
)

// open connects to a pipe. npipe dials in overlapped mode, so a write can be
// given a deadline and a stalled Discord can't hold the bridge's loop forever.
func open(path string) (io.ReadWriteCloser, error) {
	return npipe.DialTimeout(path, 350*time.Millisecond)
}
