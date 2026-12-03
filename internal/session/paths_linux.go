//go:build !windows && !darwin

package session

import (
	"os"
	"path/filepath"
)

// Dir is where MyGo keeps its state on Linux.
func Dir() string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, "MyGo Music")
}
