package src

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
)

// DevelopmentVersion is the version of a doup built without one, eg: by `go build`.
const DevelopmentVersion = "0.0.0-dev"

// proveTimeout bounds running the new executable with `--version`.
const proveTimeout = 30 * time.Second

// IsDevelopment is whether a doup of version is a development build, which is never replaced: `0.0.0-dev`, or a
// version that isn't semver.
func IsDevelopment(version string) bool {
	if version == DevelopmentVersion {
		return true
	}
	_, err := semver.StrictNewVersion(version)
	return err != nil
}

// Executable is the running executable, resolved through any symlink, so the file linked to is the one replaced. It
// must be called before anything is replaced: on Linux, the running executable's path reads `(deleted)` after.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to find the running executable: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return "", fmt.Errorf("failed to resolve the running executable %s: %w", exe, err)
	}
	return resolved, nil
}

// CheckWritable checks a file can be created in exe's dir, as Install needs to, by creating & removing one.
func CheckWritable(exe string) error {
	f, err := os.CreateTemp(filepath.Dir(exe), ".doup-check-*")
	if err != nil {
		return &NotWritableError{Executable: exe, Err: err}
	}
	_ = f.Close()
	_ = os.Remove(f.Name())
	return nil
}

// Install replaces exe with executable, the doup of version: it writes it beside exe with exe's mode, proves it reports
// version when run with `--version`, & only then swaps it in, so whenever it fails, exe is left as it was & nothing is
// left beside it. On Windows the old exe is moved aside to a `.doup-old-` file, which CleanUp deletes later.
func Install(ctx context.Context, exe string, executable []byte, version string) (err error) {
	mode := fs.FileMode(0o755)
	if info, statErr := os.Stat(exe); statErr == nil {
		mode = info.Mode().Perm()
	}

	tmp, err := os.CreateTemp(filepath.Dir(exe), ".doup-new-*"+exeSuffix)
	if err != nil {
		return &NotWritableError{Executable: exe, Err: err}
	}
	installed := false
	defer func() {
		if !installed {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(executable); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write the new doup to %s: %w", tmp.Name(), err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to write the new doup to %s: %w", tmp.Name(), err)
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return fmt.Errorf("failed to make %s executable: %w", tmp.Name(), err)
	}

	if err := prove(ctx, tmp.Name(), version); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := replace(exe, tmp.Name()); err != nil {
		return fmt.Errorf("failed to replace %s: %w", exe, err)
	}
	installed = true
	return nil
}

func versionLine(version string) string {
	return "doup version " + version
}

// prove runs the new executable with `--version`, & fails unless it exits `0` & reports version.
func prove(parent context.Context, path, version string) error {
	ctx, cancel := context.WithTimeout(parent, proveTimeout)
	defer cancel()

	var stdout []byte
	var err error
	// A file just written can briefly be "busy" on Linux, when a fork elsewhere in the process inherited its fd.
	for attempt := 0; attempt < 5; attempt++ {
		var out bytes.Buffer
		cmd := exec.CommandContext(ctx, path, "--version")
		cmd.Stdout = &out
		err = cmd.Run()
		stdout = out.Bytes()
		if err == nil || !isBusy(err) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	reported := strings.TrimSpace(string(stdout))
	if err != nil {
		if parent.Err() != nil {
			return parent.Err()
		}
		return &BrokenExecutableError{Version: version, Reported: reported, Err: err}
	}
	if reported != versionLine(version) {
		return &BrokenExecutableError{Version: version, Reported: reported}
	}
	return nil
}

// CleanUp deletes every `.doup-old-` file beside exe, left by an earlier update on Windows, as far as it can.
func CleanUp(exe string) {
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".doup-old-*"))
	for _, match := range matches {
		_ = os.Remove(match)
	}
}
