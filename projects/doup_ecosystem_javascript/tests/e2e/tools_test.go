package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

// These run the real package managers in containers against the public npm registry, so they are slow & need Docker.
func TestRealPackageManagers(t *testing.T) {
	skipIfNoDocker(t)
	node := "docker.io/library/node:24"
	for _, c := range []struct {
		name, image, pin, lock string
		init, extra            []string
	}{
		{name: "npm", image: node, pin: "npm@10.9.0", lock: "package-lock.json", init: []string{"npm", "install", "--package-lock-only", "--ignore-scripts"}},
		{name: "pnpm", image: node, pin: "pnpm@9.15.0", lock: "pnpm-lock.yaml", init: []string{"corepack", "pnpm", "install", "--lockfile-only", "--ignore-scripts"}},
		{name: "pnpm-pinned-to-yarn", image: node, pin: "yarn@4.5.0", lock: "pnpm-lock.yaml", init: []string{"corepack", "pnpm", "install", "--lockfile-only", "--ignore-scripts"}},
		{name: "yarn-pinned-to-pnpm", image: node, pin: "pnpm@9.15.0", lock: "yarn.lock", init: []string{"corepack", "yarn@stable", "install", "--mode=update-lockfile"}},
		{name: "yarn1", image: node, pin: "yarn@1.22.22", lock: "yarn.lock", init: []string{"corepack", "yarn", "install", "--ignore-scripts"}},
		{name: "yarn", image: node, pin: "yarn@4.5.0", lock: "yarn.lock", init: []string{"corepack", "yarn", "install", "--mode=update-lockfile"}},
		{name: "bun", image: "docker.io/oven/bun:1.2.20", pin: "bun@1.2.20", lock: "bun.lock", init: []string{"bun", "install", "--lockfile-only", "--ignore-scripts"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			manifest := func(ms, esr string) string {
				return `{"name":"app","private":true,"packageManager":"` + c.pin + `","dependencies":{"escape-string-regexp":"` + esr + `","ms":"` + ms + `","local-ms":"npm:ms@` + ms + `"}}`
			}
			put(t, root, "package.json", manifest("2.0.0", "4.0.0"))
			if strings.HasPrefix(c.name, "yarn") {
				put(t, root, "yarn.lock", "")
			}
			cwd := "/workspace"
			run := dockerRunner(t, root)
			_, err := run(t.Context(), sdk.RunRequest{
				Image: c.image, Command: c.init, WorkingDir: &cwd,
				Env: map[string]string{
					"HOME":                            "/container-cache/home",
					"CI":                              "true",
					"COREPACK_HOME":                   "/container-cache/corepack",
					"COREPACK_ENABLE_DOWNLOAD_PROMPT": "0",
					"COREPACK_ENABLE_AUTO_PIN":        "0",
					"COREPACK_ENABLE_STRICT":          "0",
					"pnpm_config_pm_on_fail":          "ignore", "npm_config_package_manager_strict": "false",
					"npm_config_manage_package_manager_versions": "false",
					"npm_config_cache":                           "/container-cache/npm",
					"YARN_ENABLE_IMMUTABLE_INSTALLS":             "false",
				},
			})
			require.NoError(t, err)
			require.NoError(t, os.RemoveAll(filepath.Join(root, "node_modules")))
			put(t, root, "package.json", manifest("^2.0.0", "^4.0.0"))
			if strings.HasPrefix(c.name, "yarn") {
				// Yarn keys its entries by range, so make them the ranges the manifest now declares.
				lock := strings.NewReplacer(
					"ms@2.0.0",
					"ms@^2.0.0",
					"ms@npm:2.0.0",
					"ms@npm:^2.0.0",
					"escape-string-regexp@4.0.0",
					"escape-string-regexp@^4.0.0",
					"escape-string-regexp@npm:4.0.0",
					"escape-string-regexp@npm:^4.0.0",
				)
				put(t, root, "yarn.lock", lock.Replace(read(t, root, "yarn.lock")))
			}

			p := start(t, root, run)
			d := dependency(t, p, "ms")
			require.Equal(t, "2.0.0", *d.Occurrences[0].LockedVersion, "the lock file reader reads what the real tool wrote")
			require.Equal(t, c.lock, *d.Occurrences[0].LockPath)

			require.NoError(t, p.ApplyUpdates(t.Context(), sdk.ApplyUpdatesParams{Dependency: d, To: "2.1.3"}))
			require.Equal(
				t,
				manifest("^2.0.0", "^4.0.0"),
				read(t, root, "package.json"),
				"a locked range that allows the target is left alone",
			)
			require.NoDirExists(t, filepath.Join(root, "node_modules"))
			d = dependency(t, start(t, root, nil), "ms")
			require.Equal(t, "2.1.3", *d.Occurrences[0].LockedVersion)

			esr := dependency(t, start(t, root, nil), "escape-string-regexp")
			require.NoError(t, p.ApplyUpdates(t.Context(), sdk.ApplyUpdatesParams{Dependency: esr, To: "5.0.0"}))
			require.Equal(t, manifest("^2.0.0", "^5.0.0"), read(t, root, "package.json"))
			esr = dependency(t, start(t, root, nil), "escape-string-regexp")
			require.Equal(t, "5.0.0", *esr.Occurrences[0].LockedVersion)
		})
	}
}
