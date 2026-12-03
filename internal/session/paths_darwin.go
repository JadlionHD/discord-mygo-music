//go:build darwin

package session

import (
	"os"
	"path/filepath"
)

// Dir is where MyGo keeps its state on macOS.
func Dir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Application Support", "MyGo Music")
}
