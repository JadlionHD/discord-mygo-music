//go:build windows && !amd64 && !386

package ipc

import (
	"io"
	"os"
)

// open connects to a pipe with the file API, as npipe has no syscall stubs for
// this architecture. Its writes can't be given a deadline, so the bridge's
// shutdown keeps its own bound on how long the last frame may take.
func open(path string) (io.ReadWriteCloser, error) {
	return os.OpenFile(path, os.O_RDWR, 0)
}
