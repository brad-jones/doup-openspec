package src

import (
	"bytes"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/brad-jones/doup-openspec/projects/doup_host/gen/sdk/typescript"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScriptContainer(t *testing.T) {
	ca := doupsandbox.File{Path: CAPath, Content: []byte("ca")}
	spec := scriptContainer(doupsandbox.Spec{
		Image: "docker.io/oven/bun:1-slim", Env: []string{"TOKEN=x", "HTTPS_PROXY=http://proxy"},
		Files: []doupsandbox.File{ca},
	}, &ScriptSpec{File: "tools.ts", Source: []byte("source"), Language: doupconfig.LanguageTypeScript})

	assert.Equal(t, "docker.io/oven/bun:1-slim", spec.Image)
	assert.Equal(t, []string{"bun"}, spec.Entrypoint)
	assert.Equal(t, []string{"run", "--install=fallback", "/doup/plugin/tools.ts"}, spec.Command)
	assert.Equal(t, "/doup/plugin", spec.WorkingDir)
	assert.Equal(t, []doupsandbox.File{
		ca,
		{Path: "/doup/plugin/tools.ts", Content: []byte("source"), Mode: 0o644},
		{Path: "/doup/node_modules/@doup/plugin/package.json", Content: typescript.PackageJSON, Mode: 0o644},
		{Path: "/doup/node_modules/@doup/plugin/index.js", Content: typescript.IndexJS, Mode: 0o644},
	}, spec.Files)
	assert.Equal(t, []string{
		"TOKEN=x", "HTTPS_PROXY=http://proxy", "BUN_INSTALL_CACHE_DIR=/tmp/doup-bun-cache", "DO_NOT_TRACK=1",
	}, spec.Env, "the config & proxy env as given, then the runtime's")
}

// The embedded bundle is the SDK, serving every role.
func TestEmbeddedSDK(t *testing.T) {
	for _, export := range []string{"serveEcosystem", "servePlatform", "serveNotes", "logger"} {
		assert.True(t, bytes.Contains(typescript.IndexJS, []byte("  "+export+",\n")) ||
			bytes.Contains(typescript.IndexJS, []byte("  "+export+"\n")), "the bundle exports %s", export)
	}
	assert.JSONEq(t, `{"name":"@doup/plugin","version":"0.0.0","type":"module","main":"index.js"}`,
		string(typescript.PackageJSON))
}

func TestScriptLoadsWithTheRuntimeImage(t *testing.T) {
	for name, tc := range map[string]struct {
		bot  *doupconfig.DoupBotConfigFile
		want string
	}{
		"default": {&doupconfig.DoupBotConfigFile{}, doupconfig.DefaultTypeScriptRuntime},
		"pinned by the admin": {
			&doupconfig.DoupBotConfigFile{ScriptRuntimes: doupconfig.ScriptRuntimes{TypeScript: "ghcr.io/acme/bun:1"}},
			"ghcr.io/acme/bun:1",
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := &Host{bot: tc.bot}
			spec := PluginSpec{Name: "tools", Script: &ScriptSpec{File: "tools.ts"}}
			assert.Equal(t, tc.want, h.scriptImage(spec).Image)
		})
	}
	require.Equal(t, "x", (&Host{bot: &doupconfig.DoupBotConfigFile{}}).scriptImage(PluginSpec{Image: "x"}).Image,
		"an image plugin keeps its image")
}
