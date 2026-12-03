//go:build windows

package session

import (
	"os"
	"path/filepath"
)

// Dir is where MyGo keeps its state on Windows.
func Dir() string {
	return filepath.Join(os.Getenv("APPDATA"), "MyGo Music")
}
