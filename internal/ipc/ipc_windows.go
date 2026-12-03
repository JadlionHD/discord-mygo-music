//go:build windows

package ipc

import "fmt"

// candidates are the named pipes Discord listens on.
func candidates() []string {
	paths := make([]string, 10)
	for i := range paths {
		paths[i] = fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i)
	}
	return paths
}
