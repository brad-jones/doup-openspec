package e2e

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

// Start from the real checkout, rolling a single dependency back in each disposable copy.
// The checkout's own pins (not the synthetic future releases) are the targets.
func TestDoupWorkspace(t *testing.T) {
	skip := t.Skip
	if os.Getenv("CI") != "" {
		skip = t.Fatal
	}
	base, err := filepath.Abs("../../../../../..")
	require.NoError(t, err)
	work, err := modfile.ParseWork("go.work", []byte(read(t, base, "go.work")), nil)
	require.NoError(t, err)

	// The copies resolve from the module cache, so warm it as `task lint` & the workspace would.
	warm := func(dir string, env string, args ...string) {
		cmd := exec.Command("go", args...)
		cmd.Dir, cmd.Env = dir, append(os.Environ(), env)
		if out, err := cmd.CombinedOutput(); err != nil {
			skip("can't populate the module cache in ", dir, ": ", string(out))
		}
	}
	for _, use := range work.Use {
		warm(filepath.Join(base, use.Path), "GOWORK=off", "mod", "tidy", "-diff")
	}
	warm(base, "GOFLAGS=-mod=readonly", "mod", "download")
	cache, err := exec.Command("go", "env", "GOMODCACHE").Output()
	require.NoError(t, err)

	// Derive each case from the checkout's current pins.
	requirements := func(file string) map[string]string {
		m, err := modfile.Parse(file, []byte(read(t, base, file)), nil)
		require.NoError(t, err)
		out := map[string]string{}
		for _, r := range m.Require {
			out[r.Mod.Path] = r.Mod.Version
		}
		return out
	}
	var gh, ghVersion string
	for p, v := range requirements("projects/doup_plugins/platform/github/go.mod") {
		if strings.HasPrefix(p, "github.com/google/go-github/") {
			gh, ghVersion = p, v
		}
	}
	require.NotEmpty(t, gh)
	require.Empty(t, semver.Prerelease(ghVersion))
	ghBase, _, _ := module.SplitPathVersion(gh)
	major, err := strconv.Atoi(strings.TrimPrefix(semver.Major(ghVersion), "v"))
	require.NoError(t, err)
	require.Greater(t, major, 2)
	const fallback = "golang.org/x/crypto/x509roots/fallback"
	pseudo := requirements("projects/doup_plugins/ecosystem/go/go.mod")[fallback]
	require.True(t, module.IsPseudoVersion(pseudo))
	goVersion := work.Go.Version
	parts := strings.Split(goVersion, ".")
	require.Len(t, parts, 3)
	minor, err := strconv.Atoi(parts[1])
	require.NoError(t, err)
	patch, err := strconv.Atoi(parts[2])
	require.NoError(t, err)
	olderGo := fmt.Sprintf("%s.%d.0", parts[0], minor-1)
	if patch > 0 {
		olderGo = fmt.Sprintf("%s.%d.%d", parts[0], minor, patch-1)
	}
	releasesMu.Lock()
	saved := goReleases
	goReleases = append(slices.Clone(goReleases), "go"+goVersion)
	releasesMu.Unlock()
	t.Cleanup(func() {
		releasesMu.Lock()
		goReleases = saved
		releasesMu.Unlock()
	})

	previous := fmt.Sprintf("%s/v%d", ghBase, major-1)
	for _, tc := range []struct{ kind, name, to, older string }{
		{"go", "go", goVersion, olderGo},
		{"ordinary", gh, ghVersion, ghVersion + "-rc.1"},
		{"major", previous, ghVersion, fmt.Sprintf("v%d.0.0", major-1)},
		{"pseudo", fallback, pseudo, "v0.0.0-20000101000000-aaaaaaaaaaaa"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			root := t.TempDir()
			source := os.DirFS(base)
			expected := map[string]string{}
			changed := map[string]bool{}
			target := tc.name
			if tc.kind == "major" {
				target = gh
			}
			copyFile := func(file string) error {
				data, err := fs.ReadFile(source, file)
				if err != nil {
					return err
				}
				s := string(data)
				expected[file] = s
				if path.Base(file) == "go.mod" || file == "go.work" {
					s = strings.ReplaceAll(s, target+" "+tc.to, tc.name+" "+tc.older)
				}
				if tc.kind == "major" && strings.HasSuffix(file, ".go") {
					s = strings.ReplaceAll(s, `"`+gh+`/github"`, `"`+tc.name+`/github"`)
				}
				if expected[file] != s {
					changed[file] = true
				}
				put(t, root, file, s)
				return nil
			}
			require.NoError(t, copyFile("go.work"))
			require.NoError(t, copyFile("go.work.sum"))
			require.NoError(t, fs.WalkDir(source, "projects", func(file string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					switch d.Name() {
					case "bin", ".git", "vendor", "node_modules":
						return fs.SkipDir
					}
					return nil
				}
				if !d.Type().IsRegular() {
					return nil
				}
				return copyFile(file)
			}))
			require.NotEmpty(t, changed)
			r := registry{}
			if tc.kind != "go" {
				prefix := "/" + target + "/@v/"
				r[prefix+"list"] = tc.to
				r[prefix+tc.to+".mod"] = read(t, strings.TrimSpace(string(cache)), "cache/download"+prefix+tc.to+".mod")
				if tc.kind == "pseudo" {
					r[prefix+"list"] = ""
					r["/"+target+"/@latest"] = fmt.Sprintf(`{"Version":%q}`, tc.to)
				}
				if tc.kind == "major" {
					r["/"+tc.name+"/@v/list"] = tc.older
					r["/"+tc.name+"/@v/"+tc.older+".mod"] = "module " + tc.name + "\n"
				}
			}
			local := localGo(t, root)
			run := func(ctx context.Context, r sdk.RunRequest) (sdk.RunOutput, error) {
				r.Env["GOMODCACHE"] = strings.TrimSpace(string(cache))
				r.Env["GONOSUMDB"] = "none"
				return local(ctx, r)
			}
			require.NoError(t, update(t, root, r, tc.name, tc.to, run))
			// The exact inverse of the fixture edits must recover the checkout.
			require.NoError(t, fs.WalkDir(os.DirFS(root), ".", func(name string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				want, ok := expected[name]
				if !ok || read(t, root, name) != want {
					return fmt.Errorf("unexpected change in %s", name)
				}
				delete(expected, name)
				return nil
			}))
			require.Empty(t, expected)
		})
	}
}
