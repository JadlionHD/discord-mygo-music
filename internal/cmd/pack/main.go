// Command pack builds a release archive per platform and architecture, each
// holding the whole plugin with that platform's bridge in bin/: dcmygom.exe on
// Windows, dcmygom elsewhere, as index.js asks for it. MyGo's installer picks
// the archive named for the machine it runs on.
package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

// targets are the platforms MyGo runs on.
var targets = []struct{ GOOS, GOARCH string }{
	{"windows", "amd64"},
	{"windows", "arm64"},
	{"linux", "amd64"},
	{"linux", "arm64"},
	{"darwin", "amd64"},
	{"darwin", "arm64"},
}

// contents is what the plugin needs at run time, and nothing else.
var contents = []string{
	"plugin.json",
	"index.js",
	"locales",
	"assets",
	"LICENSE",
	"PRIVACY.md",
	"README.md",
}

// bridgePath is where index.js looks for the program on a platform: a program
// on Windows is an .exe, and a program elsewhere is not.
func bridgePath(goos string) string {
	return filepath.ToSlash(filepath.Join("bin", bridgeName(goos)))
}

func bridgeName(goos string) string {
	if goos == "windows" {
		return "dcmygom.exe"
	}
	return "dcmygom"
}

func main() {
	root, err := repoRoot()
	if err != nil {
		fail(err)
	}
	dist := filepath.Join(root, "dist")
	if err := os.MkdirAll(dist, 0o755); err != nil {
		fail(err)
	}

	for _, t := range targets {
		name := fmt.Sprintf("dcmygom-%s-%s.zip", t.GOOS, t.GOARCH)
		if err := packageOne(root, filepath.Join(dist, name), t.GOOS, t.GOARCH); err != nil {
			fail(fmt.Errorf("%s: %w", name, err))
		}
		fmt.Println("packaged dist/" + name)
	}
}

// packageOne builds the bridge for a platform and writes the archive holding
// it with the plugin.
func packageOne(root, archive, goos, goarch string) error {
	stage, err := os.MkdirTemp("", "dcmygom-package-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	binary := filepath.Join(stage, filepath.FromSlash(bridgePath(goos)))
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		return err
	}
	build := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w", "-o", binary, "./internal/cmd/dcmygom")
	build.Dir = root
	build.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("building for %s/%s: %w", goos, goarch, err)
	}

	for _, name := range contents {
		if err := copyInto(filepath.Join(root, name), filepath.Join(stage, name)); err != nil {
			return err
		}
	}
	return writeZip(archive, stage, bridgePath(goos))
}

// copyInto copies a file or a folder, as the archive has them.
func copyInto(from, to string) error {
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFile(from, to, info.Mode().Perm())
	}
	return filepath.WalkDir(from, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return copyFile(path, target, info.Mode().Perm())
	})
}

func copyFile(from, to string, perm os.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// writeZip packs everything in dir, keeping the bridge executable: the
// installer restores that bit only where the archive has it.
func writeZip(archive, dir, executable string) error {
	f, err := os.Create(archive)
	if err != nil {
		return err
	}
	z := zip.NewWriter(f)

	err = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil || rel == "." {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}

		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		header.Method = zip.Deflate
		if entry.IsDir() {
			header.Name += "/"
			header.Method = zip.Store
		} else if header.Name == executable {
			header.SetMode(0o755)
		} else {
			header.SetMode(0o644)
		}

		w, err := z.CreateHeader(header)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		return addFile(w, path)
	})

	if err == nil {
		err = z.Close()
	} else {
		z.Close()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

func addFile(w io.Writer, path string) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	_, err = io.Copy(w, src)
	return err
}

// repoRoot is the folder holding go.mod, from wherever this runs.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no go.mod above this folder")
		}
		dir = parent
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "pack:", err)
	os.Exit(1)
}
