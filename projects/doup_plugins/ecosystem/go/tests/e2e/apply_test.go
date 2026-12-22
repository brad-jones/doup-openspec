package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
	"golang.org/x/mod/sumdb/dirhash"
)

type registry map[string]string

func (r registry) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	text, ok := r[req.URL.Path]
	if !ok {
		http.NotFound(w, req)
		return
	}
	_, _ = io.WriteString(w, text)
}

// Serve the same tiny module to the plugin and to the actual Go command.
func (r registry) publish(t *testing.T, name, v, mod string, files map[string]string) string {
	t.Helper()
	base := "/" + name + "/@v/"
	r[base+"list"] += v + "\n"
	r[base+v+".mod"] = mod
	r[base+v+".info"] = fmt.Sprintf(`{"Version":%q,"Time":"2026-02-01T00:00:00Z"}`, v)
	r["/"+name+"/@latest"] = r[base+v+".info"]
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	files["go.mod"] = mod
	var names []string
	for file, body := range files {
		full := name + "@" + v + "/" + file
		names = append(names, full)
		entry, err := z.Create(full)
		require.NoError(t, err)
		_, err = io.WriteString(entry, body)
		require.NoError(t, err)
	}
	require.NoError(t, z.Close())
	r[base+v+".zip"] = buf.String()
	hash := func(names []string) string {
		h, err := dirhash.Hash1(names, func(n string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(files[strings.TrimPrefix(n, name+"@"+v+"/")])), nil
		})
		require.NoError(t, err)
		return h
	}
	return name + " " + v + " " + hash(names) + "\n" + name + " " + v + "/go.mod " + hash([]string{"go.mod"}) + "\n"
}

func localGo(t *testing.T, root string) runner {
	t.Helper()
	// go compares its working dir, which the OS reports with symlinks resolved, with GOWORK & friends. macOS's temp dir
	// is under the /var symlink, so resolve root to keep them comparable.
	root, err := filepath.EvalSymlinks(root)
	require.NoError(t, err)
	cache := t.TempDir()
	return func(ctx context.Context, r sdk.RunRequest) (sdk.RunOutput, error) {
		if r.Command[0] != "go" || r.WorkingDir == nil || !strings.HasPrefix(*r.WorkingDir, "/workspace") {
			return sdk.RunOutput{}, sdk.ErrRunInvalidRequest
		}
		cmd := exec.CommandContext(ctx, "go", r.Command[1:]...)
		cmd.Dir = root + strings.TrimPrefix(*r.WorkingDir, "/workspace")
		cmd.Env = append(os.Environ(), "GONOSUMDB=example.org,github.com/google/go-github,gopkg.in")
		for k, v := range r.Env {
			v = strings.Replace(v, "/container-cache", cache, 1)
			v = strings.Replace(v, "/workspace", root, 1)
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			if cmd.ProcessState == nil {
				return sdk.RunOutput{}, err
			}
			code := int64(cmd.ProcessState.ExitCode())
			return sdk.RunOutput{}, sdk.ErrRunExited.WithData(
				sdk.RunExitedData{Code: &code, Stderr: stderr.String(), Stdout: stdout.String()},
			)
		}
		return sdk.RunOutput{Stdout: stdout.String(), Stderr: stderr.String()}, nil
	}
}

func update(t *testing.T, root string, reg registry, name, to string, run runner) error {
	t.Helper()
	s := httptest.NewServer(reg)
	t.Cleanup(s.Close)
	env := "GOPROXY=" + s.URL
	d := dep(t, start(t, root, nil, env), name)
	return start(t, root, run, env).ApplyUpdates(t.Context(), sdk.ApplyUpdatesParams{Dependency: d, To: to})
}

func TestRealUpdate(t *testing.T) {
	r := registry{}
	for _, v := range []string{"v1.0.0", "v1.1.0"} {
		r.publish(
			t,
			"example.org/lib",
			v,
			"module example.org/lib\n\ngo 1.24.0\n",
			map[string]string{"lib.go": "package lib\n"},
		)
	}

	// The modules have a cycle, but the packages do not: c -> a -> b -> a/base -> lib.
	t.Run("cyclic modules", func(t *testing.T) {
		root := t.TempDir()
		r := registry{}
		r.publish(
			t,
			"example.org/lib",
			"v1.1.0",
			"module example.org/lib\ngo 1.24.0\n",
			map[string]string{"lib.go": "package lib"},
		)
		const a = "require example.org/a v0.0.0\nreplace example.org/a => ../a\n"
		const b = "require example.org/b v0.0.0\nreplace example.org/b => ../b\n"
		put(t, root, "a/go.mod", "module example.org/a\ngo 1.27.5\n"+b+"require example.org/lib v1.0.0\n")
		put(t, root, "a/a.go", "package a\nimport _ \"example.org/b\"\n")
		put(t, root, "a/base/base.go", "package base\nimport _ \"example.org/lib\"\n")
		put(t, root, "b/go.mod", "module example.org/b\ngo 1.27.5\n"+a)
		put(t, root, "b/b.go", "package b\nimport _ \"example.org/a/base\"\n")
		put(t, root, "c/go.mod", "module example.org/c\ngo 1.27.5\n"+a+b)
		put(t, root, "c/c.go", "package c\nimport _ \"example.org/a\"\nimport _ \"example.org/b\"\n")
		require.NoError(t, update(t, root, r, "example.org/lib", "v1.1.0", localGo(t, root)))
		for _, dir := range []string{"a", "b", "c"} {
			require.Contains(t, read(t, root, dir+"/go.sum"), "example.org/lib v1.1.0 h1:")
		}
	})
	for _, scope := range []string{"standalone", "module-vendor", "workspace", "workspace-vendor"} {
		t.Run(scope, func(t *testing.T) {
			root := t.TempDir()
			put(t, root, "lib/go.mod", "module example.org/adapter\n\ngo 1.27.5\n\nrequire example.org/lib v1.0.0\n")
			put(t, root, "lib/main.go", "package adapter\nimport _ \"example.org/lib\"\n")
			unrelated := "module other\n\ngo 1.27.5\n"
			put(t, root, "other/go.mod", unrelated)
			put(t, root, "other/other.go", "package other")
			work := strings.HasPrefix(scope, "workspace")
			if work {
				// The member is unpublished. Only the workspace can resolve this version.
				put(
					t,
					root,
					"go.work",
					"go 1.27.5\n\nuse (\n\t./app\n\t./lib\n\t./other\n)\n\nreplace example.org/adapter v0.0.0 => ./lib\n",
				)
				put(t, root, "app/go.mod", "module app\n\ngo 1.27.5\n\nrequire example.org/adapter v0.0.0\n")
			} else {
				put(
					t,
					root,
					"app/go.mod",
					"module example.org/app\n\ngo 1.27.5\n\nrequire example.org/adapter v0.0.0\n\nreplace example.org/adapter => ../lib\n",
				)
				put(
					t,
					root,
					"app/tests/go.mod",
					"module tests\n\ngo 1.27.5\n\nrequire example.org/app v0.0.0\n\nreplace example.org/app => ..\n\nreplace example.org/adapter => ../../lib\n",
				)
				put(t, root, "app/tests/check_test.go", "package tests\nimport _ \"example.org/app\"\n")
			}
			put(t, root, "app/app.go", "package app\nimport _ \"example.org/adapter\"\n")
			vendor := "lib/vendor/modules.txt"
			if work {
				vendor = "vendor/modules.txt"
			}
			if strings.HasSuffix(scope, "vendor") {
				put(t, root, vendor, "")
			}
			require.NoError(t, update(t, root, r, "example.org/lib", "v1.1.0", localGo(t, root)))
			require.Contains(t, read(t, root, "lib/go.mod"), "example.org/lib v1.1.0")
			require.Contains(t, read(t, root, "lib/go.sum"), "example.org/lib v1.1.0 h1:")
			require.Equal(t, unrelated, read(t, root, "other/go.mod"))
			if !work {
				require.Contains(t, read(t, root, "app/tests/go.mod"), "example.org/lib v1.1.0 // indirect")
			} else {
				require.NotContains(t, read(t, root, "app/go.mod"), "replace")
			}
			if strings.HasSuffix(scope, "vendor") {
				require.Contains(t, read(t, root, vendor), "example.org/lib v1.1.0")
			} else {
				require.NoFileExists(t, filepath.Join(root, vendor))
			}
		})
	}
}

func TestPseudo(t *testing.T) {
	const old = "v0.0.0-20260101000000-aaaaaaaaaaaa"
	const v = "v0.0.0-20260201000000-bbbbbbbbbbbb"
	r := registry{}
	r.publish(
		t,
		"example.org/lib",
		v,
		"module example.org/lib\ngo 1.24.0\n",
		map[string]string{"lib.go": "package lib\n"},
	)
	r["/example.org/lib/@v/list"] = ""
	root := t.TempDir()
	put(t, root, "go.mod", "module a\n\ngo 1.27.5\n\nrequire example.org/lib "+old+"\n")
	put(t, root, "a.go", "package a\nimport _ \"example.org/lib\"\n")
	s := httptest.NewServer(r)
	defer s.Close()
	c := start(t, root, nil, "GOPROXY="+s.URL)
	d := dep(t, c, "example.org/lib")
	notes, err := c.FetchReleaseNotes(t.Context(), sdk.EcosystemFetchReleaseNotesParams{Dependency: d, To: v})
	require.NoError(t, err)
	require.Len(t, notes, 1)
	require.Equal(t, v, notes[0].Version)
	require.NoError(t, update(t, root, r, d.Name, v, localGo(t, root)))
	require.Contains(t, read(t, root, "go.mod"), v)
}

func TestRevalidate(t *testing.T) {
	root := t.TempDir()
	before := "module a\ngo 1.27.4\n"
	put(t, root, "go.mod", before)
	c := start(t, root, nil)
	d := dep(t, c, "go")
	try := func(d sdk.Dependency, v string, want error) {
		err := c.ApplyUpdates(t.Context(), sdk.ApplyUpdatesParams{Dependency: d, To: v})
		require.ErrorIs(t, err, want)
		require.Equal(t, before, read(t, root, "go.mod"))
	}
	try(d, "1.26.0", sdk.ErrInvalidInput)
	other := "http://example.org"
	d.Registry = &other
	try(d, "1.27.5", sdk.ErrInvalidInput)
	d.Registry = nil
	put(t, root, "b/go.mod", before)
	try(d, "1.27.5", sdk.ErrInvalidWorkspace)
	d = dep(t, c, "go")
	put(t, root, "b/go.mod", "module b\ngo 1.27.5\n")
	try(d, "1.28.0", sdk.ErrInvalidWorkspace)
	require.NoError(t, os.Remove(filepath.Join(root, "b/go.mod")))
	try(d, "1.28.0", sdk.ErrInvalidWorkspace)
	require.NoError(t, os.Symlink(filepath.Join(root, "go.mod"), filepath.Join(root, "b/go.mod")))
	try(d, "1.28.0", sdk.ErrInvalidInput)
	d.Occurrences[0].ManifestPath = "../go.mod"
	try(d, "1.28.0", sdk.ErrInvalidInput)
}

func simulated(_ context.Context, r sdk.RunRequest) (sdk.RunOutput, error) {
	if r.Command[1] == "env" {
		return sdk.RunOutput{Stdout: "go1.28.0\n"}, nil
	}
	return sdk.RunOutput{}, nil
}

func TestCoordinated(t *testing.T) {
	root := t.TempDir()
	var work strings.Builder
	work.WriteString("go 1.27.5\nuse (\n")
	layout := strings.Fields(`doup_bindgen doup_bindgen/tests doup_config doup_config/tests doup_git doup_git/tests
	doup_host doup_host/tests doup_jsonrpc doup_netrule doup_openrpc doup_plugin doup_plugin/tests
	doup_plugins/platform/github doup_plugins/platform/github/tests doup_proxy doup_proxy/tests doup_sandbox doup_sandbox/tests`)
	for _, dir := range layout {
		fmt.Fprintf(&work, " ./projects/%s\n", dir)
		put(t, root, "projects/"+dir+"/go.mod", "module example.org/"+dir+"\ngo 1.27.5 // minimum\n")
	}
	work.WriteString(")\n")
	put(t, root, "go.work", work.String())
	put(t, root, ".go-version", "1.27.5")
	d := dep(t, start(t, root, nil), "go")
	require.Len(t, d.Occurrences, 20)
	c := start(t, root, simulated)
	require.NoError(t, c.ApplyUpdates(t.Context(), sdk.ApplyUpdatesParams{Dependency: d, To: "1.28.0"}))
	for _, dir := range layout {
		require.Equal(t, "module example.org/"+dir+"\ngo 1.28.0 // minimum\n", read(t, root, "projects/"+dir+"/go.mod"))
	}
	require.Equal(t, strings.Replace(work.String(), "1.27.5", "1.28.0", 1), read(t, root, "go.work"))
	require.Equal(t, "1.27.5", read(t, root, ".go-version"))
}

// Go's own tidy removes a preference that only repeats the minimum, so the update must too.
func TestRedundantPreference(t *testing.T) {
	root := t.TempDir()
	put(t, root, "go.mod", "module a\n\ngo 1.27.4\n\ntoolchain go1.27.4\n")
	put(t, root, "go.work", "go 1.27.4\n\ntoolchain go1.27.4\n\nuse .\n")
	put(t, root, "a.go", "package a\n")
	d := dep(t, start(t, root, nil), "go")
	c := start(t, root, localGo(t, root))
	require.NoError(t, c.ApplyUpdates(t.Context(), sdk.ApplyUpdatesParams{Dependency: d, To: "1.27.5"}))
	require.Equal(t, "module a\n\ngo 1.27.5\n", read(t, root, "go.mod"))
	require.Equal(t, "go 1.27.5\n\nuse .\n", read(t, root, "go.work"))
}

func TestWorkspaceFork(t *testing.T) {
	r := registry{}
	r.publish(
		t,
		"example.org/lib",
		"v1.0.0",
		"module example.org/lib\ngo 1.24.0\n",
		map[string]string{"lib.go": "package lib\n"},
	)
	for _, v := range []string{"v1.2.3", "v1.3.0"} {
		// A fork that keeps the original module declaration.
		r.publish(
			t,
			"example.org/fork",
			v,
			"module example.org/lib\ngo 1.24.0\n",
			map[string]string{"lib.go": "package lib\n"},
		)
	}
	root := t.TempDir()
	const work = "go 1.27.5\n\nuse ./app\n\nreplace example.org/lib v1.0.0 => example.org/fork %s\n"
	const mod = "module app\n\ngo 1.27.5\n\nrequire example.org/lib v1.0.0\n"
	const src = "package app\n\nimport _ \"example.org/lib\"\n"
	put(t, root, "go.work", fmt.Sprintf(work, "v1.2.3"))
	put(t, root, "app/go.mod", mod)
	put(t, root, "app/app.go", src)
	require.NoError(t, update(t, root, r, "example.org/fork", "v1.3.0", localGo(t, root)))
	require.Equal(t, fmt.Sprintf(work, "v1.3.0"), read(t, root, "go.work"))
	require.Equal(t, mod, read(t, root, "app/go.mod"))
	require.Equal(t, src, read(t, root, "app/app.go"))
	require.Contains(t, read(t, root, "go.work.sum"), "example.org/fork v1.3.0 h1:")
}
