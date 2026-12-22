package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Masterminds/semver/v3"
)

// step is one command of a package manager, run in its own container.
type step struct {
	command []string
}

// minBun is the oldest Bun with `install --lockfile-only` & `--save-text-lockfile`.
const minBun = "1.1.43"

func (k kind) toolName() string {
	switch k {
	case kindYarn1, kindYarn2:
		return "yarn"
	}
	return string(k)
}

// pinnedVersion is the version the project's `packageManager` pins, when it names the project's package manager.
func pinnedVersion(pin string, k kind) string {
	name, version, ok := strings.Cut(pin, "@")
	if !ok || name != k.toolName() {
		return ""
	}
	version, _, _ = strings.Cut(version, "+")
	if _, err := semver.StrictNewVersion(version); err != nil {
		return ""
	}
	return version
}

// bunTag is the version of the bun image to run: the pinned one, a .bun-version's, else the plugin's default.
func bunTag(root string, proj *project) string {
	v := pinnedVersion(proj.pin, kindBun)
	if v == "" {
		if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(proj.dir), ".bun-version")); err == nil {
			s := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(string(data)), "bun-"), "v")
			if _, err := semver.StrictNewVersion(s); err == nil {
				v = s
			}
		}
	}
	if v == "" {
		return defaultBunTag
	}
	if semver.MustParse(v).LessThan(semver.MustParse(minBun)) {
		return minBun
	}
	return v
}

func (c config) imageFor(root string, proj *project) string {
	if proj.kind == kindBun {
		if c.bunImage != "" {
			return c.bunImage
		}
		return defaultBunImage + ":" + bunTag(root, proj)
	}
	if c.nodeImage != "" {
		return c.nodeImage
	}
	return defaultNodeImage
}

const cacheDir = "/container-cache"

// toolEnv keeps the package managers' caches in the cache dir & stops them prompting, pinning themselves or phoning
// home.
func toolEnv(k kind) map[string]string {
	env := map[string]string{
		"HOME":                            cacheDir + "/home",
		"CI":                              "true",
		"COREPACK_HOME":                   cacheDir + "/corepack",
		"COREPACK_ENABLE_DOWNLOAD_PROMPT": "0",
		"COREPACK_ENABLE_AUTO_PIN":        "0",
		"COREPACK_ENABLE_STRICT":          "0", // a packageManager for another tool is not this tool\'s business
		"npm_config_cache":                cacheDir + "/npm",
		"npm_config_update_notifier":      "false",
		"npm_config_fund":                 "false",
		"npm_config_audit":                "false",
	}
	switch k {
	case kindBun:
		env["BUN_INSTALL_CACHE_DIR"] = cacheDir + "/bun/install-cache"
	case kindPNPM:
		env["npm_config_store_dir"] = cacheDir + "/pnpm-store"
		env["npm_config_package_manager_strict"] = "false"
		env["npm_config_manage_package_manager_versions"] = "false"
		env["pnpm_config_pm_on_fail"] = "ignore"
		env["pnpm_config_store_dir"] = cacheDir + "/pnpm-store"
	case kindYarn1:
		env["YARN_CACHE_FOLDER"] = cacheDir + "/yarn-cache"
	case kindYarn2:
		env["YARN_GLOBAL_FOLDER"] = cacheDir + "/yarn-berry"
		env["YARN_ENABLE_IMMUTABLE_INSTALLS"] = "false"
		env["YARN_ENABLE_SCRIPTS"] = "false"
		env["YARN_ENABLE_TELEMETRY"] = "false"
	}
	return env
}

// launcher is the command that starts the package manager at the project's pinned version.
func launcher(k kind, pin string) []string {
	switch k {
	case kindBun:
		return []string{"bun"}
	case kindNPM:
		if v := pinnedVersion(pin, k); v != "" {
			return []string{"npx", "--yes", "npm@" + v}
		}
		return []string{"npm"}
	case kindPNPM:
		return []string{"corepack", "pnpm"}
	case kindYarn2:
		if pinnedVersion(pin, k) == "" {
			return []string{"corepack", "yarn@stable"}
		}
	}
	return []string{"corepack", "yarn"}
}

// refreshStep brings a lock file in line with the manifests, installing nothing it can avoid & running no scripts.
func refreshStep(k kind, pin string, migrate bool) step {
	cmd := launcher(k, pin)
	switch k {
	case kindBun:
		cmd = append(cmd, "install", "--lockfile-only", "--ignore-scripts")
		if migrate {
			cmd = append(cmd, "--save-text-lockfile")
		}
	case kindNPM:
		cmd = append(cmd, "install", "--package-lock-only", "--ignore-scripts", "--no-audit", "--no-fund")
	case kindPNPM:
		cmd = append(cmd, "install", "--lockfile-only", "--no-frozen-lockfile", "--ignore-scripts")
	case kindYarn2:
		cmd = append(cmd, "install", "--mode=update-lockfile")
	case kindYarn1:
		cmd = append(cmd, "install", "--ignore-scripts", "--ignore-engines", "--non-interactive")
	}
	return step{command: cmd}
}

// updateStep moves the named dependencies in the lock file to the newest versions their ranges allow.
func updateStep(k kind, pin string, aliases []string, workspaces bool) step {
	cmd := launcher(k, pin)
	switch k {
	case kindBun:
		cmd = append(cmd, "update")
		cmd = append(cmd, aliases...)
		cmd = append(cmd, "--lockfile-only", "--ignore-scripts")
	case kindNPM:
		cmd = append(cmd, "update")
		cmd = append(cmd, aliases...)
		cmd = append(cmd, "--package-lock-only", "--ignore-scripts", "--no-audit", "--no-fund")
		if workspaces {
			cmd = append(cmd, "--workspaces", "--include-workspace-root")
		}
	case kindPNPM:
		cmd = append(cmd, "update")
		cmd = append(cmd, aliases...)
		cmd = append(cmd, "--lockfile-only", "--ignore-scripts")
		if workspaces {
			cmd = append(cmd, "--recursive")
		}
	case kindYarn2:
		// Recursively, which re-resolves the matching descriptors as they are, rather than looking the name up as the
		// package it may only be an alias of.
		cmd = append(cmd, "up", "-R")
		cmd = append(cmd, aliases...)
		cmd = append(cmd, "--mode=update-lockfile")
	case kindYarn1:
		cmd = append(cmd, "upgrade")
		cmd = append(cmd, aliases...)
		cmd = append(cmd, "--ignore-scripts", "--ignore-engines", "--non-interactive")
	}
	return step{command: cmd}
}
