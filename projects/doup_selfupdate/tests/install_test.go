package tests

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupselfupdate "github.com/brad-jones/doup-openspec/projects/doup_selfupdate"
)

// The tests below install over real files, with fake doups built once by TestMain. They need no network, so they run
// with `-short` too, & on every platform.

var exeSuffix = map[bool]string{true: ".exe", false: ""}[runtime.GOOS == "windows"]

// fakes are the fake doups' executables, by the version they report.
var fakes = map[string][]byte{}

func TestMain(m *testing.M) {
	os.Exit(func() int {
		dir, err := os.MkdirTemp("", "doup-selfupdate-fakes-")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer func() { _ = os.RemoveAll(dir) }()
		for _, version := range []string{"0.1.2", "0.1.9", "0.2.0"} {
			out := filepath.Join(dir, "fakedoup-"+version+exeSuffix)
			build := exec.Command("go", "build", "-ldflags", "-X main.version="+version, "-o", out, "./testdata/fakedoup")
			build.Env = append(os.Environ(), "CGO_ENABLED=0")
			if output, err := build.CombinedOutput(); err != nil {
				fmt.Fprintf(os.Stderr, "failed to build the fake doup %s: %v\n%s", version, err, output)
				return 1
			}
			if fakes[version], err = os.ReadFile(out); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
		return m.Run()
	}())
}

// installed writes the fake doup of version to dir/doup with mode, as if it were the installed doup.
func installed(t *testing.T, dir, version string, mode os.FileMode) string {
	t.Helper()
	exe := filepath.Join(dir, "doup"+exeSuffix)
	require.NoError(t, os.WriteFile(exe, fakes[version], mode))
	require.NoError(t, os.Chmod(exe, mode))
	return exe
}

func run(t *testing.T, exe string, args ...string) string {
	t.Helper()
	out, err := exec.Command(exe, args...).Output()
	require.NoError(t, err)
	return strings.TrimSpace(string(out))
}

// entries are the names in dir, other than the `.doup-old-` files Windows leaves.
func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := []string{}
	for _, entry := range list {
		if runtime.GOOS == "windows" && strings.HasPrefix(entry.Name(), ".doup-old-") {
			continue
		}
		names = append(names, entry.Name())
	}
	slices.Sort(names)
	return names
}

func TestReplaced(t *testing.T) {
	dir := t.TempDir()
	exe := installed(t, dir, "0.1.2", 0o750)

	require.NoError(t, doupselfupdate.Install(context.Background(), exe, fakes["0.2.0"], "0.2.0"))

	assert.Equal(t, "doup version 0.2.0", run(t, exe, "--version"))
	if runtime.GOOS != "windows" {
		info, err := os.Stat(exe)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o750), info.Mode().Perm())
	}
	assert.Equal(t, []string{"doup" + exeSuffix}, entries(t, dir))
}

func TestLinkedIntoThePath(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "opt")
	bin := filepath.Join(root, "bin")
	require.NoError(t, os.MkdirAll(target, 0o755))
	require.NoError(t, os.MkdirAll(bin, 0o755))
	exe := installed(t, target, "0.1.2", 0o755)
	link := filepath.Join(bin, "doup"+exeSuffix)
	if err := os.Symlink(exe, link); err != nil {
		t.Skipf("symlinks can't be made here: %v", err)
	}

	// Run through the link, doup resolves itself to the file linked to.
	resolved := run(t, link, "--executable")
	wantResolved, err := filepath.EvalSymlinks(exe)
	require.NoError(t, err)
	assert.Equal(t, wantResolved, resolved)

	require.NoError(t, doupselfupdate.Install(context.Background(), resolved, fakes["0.2.0"], "0.2.0"))

	assert.Equal(t, "doup version 0.2.0", run(t, link, "--version"))
	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink, "%s is still a symlink", link)
	linkedTo, err := os.Readlink(link)
	require.NoError(t, err)
	assert.Equal(t, exe, linkedTo)
}

func TestWrongVersion(t *testing.T) {
	dir := t.TempDir()
	exe := installed(t, dir, "0.1.2", 0o755)

	err := doupselfupdate.Install(context.Background(), exe, fakes["0.1.9"], "0.2.0")
	var broken *doupselfupdate.BrokenExecutableError
	require.ErrorAs(t, err, &broken)
	assert.Equal(t, "doup version 0.1.9", broken.Reported)
	assert.Contains(t, err.Error(), "doesn't work")
	assert.Contains(t, err.Error(), "doup version 0.1.9")

	assert.Equal(t, "doup version 0.1.2", run(t, exe, "--version"))
	assert.Equal(t, []string{"doup" + exeSuffix}, entries(t, dir))
}

func TestNotAnExecutable(t *testing.T) {
	dir := t.TempDir()
	exe := installed(t, dir, "0.1.2", 0o755)

	err := doupselfupdate.Install(context.Background(), exe, []byte("not an executable"), "0.2.0")
	var broken *doupselfupdate.BrokenExecutableError
	require.ErrorAs(t, err, &broken)

	assert.Equal(t, "doup version 0.1.2", run(t, exe, "--version"))
	assert.Equal(t, []string{"doup" + exeSuffix}, entries(t, dir))
}

func TestInstallCancelled(t *testing.T) {
	dir := t.TempDir()
	exe := installed(t, dir, "0.1.2", 0o755)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := doupselfupdate.Install(ctx, exe, fakes["0.2.0"], "0.2.0")
	require.ErrorIs(t, err, context.Canceled)

	assert.Equal(t, "doup version 0.1.2", run(t, exe, "--version"))
	assert.Equal(t, []string{"doup" + exeSuffix}, entries(t, dir))
}

func TestInstalledByRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a dir can't be made read-only on Windows with a mode")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only dir")
	}
	dir := t.TempDir()
	exe := installed(t, dir, "0.1.2", 0o755)
	require.NoError(t, os.Chmod(dir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	err := doupselfupdate.CheckWritable(exe)
	var notWritable *doupselfupdate.NotWritableError
	require.ErrorAs(t, err, &notWritable)
	assert.Contains(t, err.Error(), exe)
	assert.Contains(t, err.Error(), "download the release from its page")

	assert.Equal(t, "doup version 0.1.2", run(t, exe, "--version"))
}

func TestWritable(t *testing.T) {
	dir := t.TempDir()
	exe := installed(t, dir, "0.1.2", 0o755)

	require.NoError(t, doupselfupdate.CheckWritable(exe))
	assert.Equal(t, []string{"doup" + exeSuffix}, entries(t, dir))
}

func TestWindowsLeftover(t *testing.T) {
	dir := t.TempDir()
	exe := installed(t, dir, "0.1.2", 0o755)
	for _, name := range []string{".doup-old-1a2b.exe", ".doup-old-3c4d", "keep.txt", ".doup-other"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644))
	}

	doupselfupdate.CleanUp(exe)

	list, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := []string{}
	for _, entry := range list {
		names = append(names, entry.Name())
	}
	slices.Sort(names)
	assert.Equal(t, []string{".doup-other", "doup" + exeSuffix, "keep.txt"}, names)
}
