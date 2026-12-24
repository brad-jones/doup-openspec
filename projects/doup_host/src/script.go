package src

import (
	"path"

	"github.com/brad-jones/doup-openspec/projects/doup_host/gen/sdk/typescript"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// Where a script plugin's container holds its script & the SDK, see ADR-0067.
const (
	// ScriptDir is the dir a script is written to, & runs from.
	ScriptDir = "/doup/plugin"
	// sdkDir is where the TypeScript SDK is, so a script beside it imports it as `@doup/plugin`.
	sdkDir = "/doup/node_modules/@doup/plugin"
)

// scriptContainer makes spec, whose Image is already the script's runtime, run the script in it: `bun run
// --install=fallback`, which resolves `@doup/plugin` from the SDK written beside it & still installs the script's
// inline, versioned imports as it starts. It runs from ScriptDir, so a repo's own bunfig.toml or node_modules never
// apply.
func scriptContainer(spec doupsandbox.Spec, script *ScriptSpec) doupsandbox.Spec {
	file := path.Join(ScriptDir, script.File)
	spec.Entrypoint = []string{"bun"}
	spec.Command = []string{"run", "--install=fallback", file}
	spec.WorkingDir = ScriptDir
	spec.Files = append(append([]doupsandbox.File{}, spec.Files...),
		doupsandbox.File{Path: file, Content: script.Source, Mode: 0o644},
		doupsandbox.File{Path: sdkDir + "/package.json", Content: typescript.PackageJSON, Mode: 0o644},
		doupsandbox.File{Path: sdkDir + "/index.js", Content: typescript.IndexJS, Mode: 0o644},
	)
	// An ecosystem's container runs as its workspace's owner, whose home may not be writable, so Bun's install cache
	// goes to /tmp.
	spec.Env = append(append([]string{}, spec.Env...), "BUN_INSTALL_CACHE_DIR=/tmp/doup-bun-cache", "DO_NOT_TRACK=1")
	return spec
}
