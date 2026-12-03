//go:build windows

package ipc

import (
	"fmt"
	"io"
	"os"
)

// candidates are the named pipes Discord listens on.
func candidates() []string {
	paths := make([]string, 10)
	for i := range paths {
		paths[i] = fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i)
	}
	return paths
}

func open(path string) (io.ReadWriteCloser, error) {
	return os.OpenFile(path, os.O_RDWR, 0)
}
