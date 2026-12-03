//go:build !windows

package ipc

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// candidates are the Unix sockets Discord listens on, as the places it puts
// them: this machine's runtime directory first, then the temporary ones.
func candidates() []string {
	dirs := []string{os.Getenv("XDG_RUNTIME_DIR")}
	if runtime.GOOS == "darwin" {
		dirs = append(dirs, os.Getenv("TMPDIR"))
	}
	dirs = append(dirs, os.Getenv("TMPDIR"), os.Getenv("TMP"), os.Getenv("TEMP"), "/tmp")

	var paths []string
	seen := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" || seen[dir] {
			continue
		}
		seen[dir] = true
		for i := 0; i < 10; i++ {
			paths = append(paths, filepath.Join(dir, fmt.Sprintf("discord-ipc-%d", i)))
		}
	}
	return paths
}

func open(path string) (io.ReadWriteCloser, error) {
	return net.DialTimeout("unix", path, 350*time.Millisecond)
}
