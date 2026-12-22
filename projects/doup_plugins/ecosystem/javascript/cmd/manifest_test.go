package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func names(ds []decl) map[string]string {
	out := map[string]string{}
	for _, d := range ds {
		out[d.name] = d.rng
	}
	return out
}

func TestManifestDeclsSkipsUnsupportedSpecs(t *testing.T) {
	ds, err := manifestDecls("package.json", []byte(`{
	"dependencies": {"a": "workspace:*", "b": "github:acme/b", "c": "latest", "d": "npm:real@^1.0.0", "e": "^2.0.0", "f": "not a range", "g": "catalog:"},
	"peerDependencies": {"p": "^1.0.0"}
}`))
	require.NoError(t, err)
	require.Equal(t, map[string]string{"real": "^1.0.0", "e": "^2.0.0", "p": "^1.0.0"}, names(ds))
	for _, d := range ds {
		if d.name == "real" {
			require.Equal(t, "d", d.alias)
			require.Equal(t, "npm:real@", d.prefix)
		}
		require.Equal(t, d.name == "p", d.peer)
	}
}

func TestManifestDeclsOverridesAndCatalogs(t *testing.T) {
	ds, err := manifestDecls("package.json", []byte(`{
	"overrides": {"foo": {".": "1.2.3", "bar": "^2.0.0"}, "baz@^1": "3.0.0"},
	"resolutions": {"**/qux": "4.0.0", "a/@s/b": "5.0.0"},
	"pnpm": {"overrides": {"p": "6.0.0"}},
	"catalog": {"react": "^18.2.0"},
	"catalogs": {"legacy": {"vue": "^2.7.0"}},
	"workspaces": {"packages": ["a"], "catalog": {"svelte": "^4.0.0"}}
}`))
	require.NoError(t, err)
	require.Equal(t, map[string]string{
		"foo": "1.2.3", "bar": "^2.0.0", "baz": "3.0.0", "qux": "4.0.0", "@s/b": "5.0.0", "p": "6.0.0",
		"react": "^18.2.0", "vue": "^2.7.0", "svelte": "^4.0.0",
	}, names(ds))
}

func TestOverrideNames(t *testing.T) {
	for key, want := range map[string]string{
		"foo@^1>bar": "bar", "foo>bar@2": "bar", "foo@>=1": "foo", "foo@>1 <3": "foo", "@s/a>@s/b": "@s/b", "foo": "foo", "a/@s/b": "@s/b",
	} {
		require.Equal(t, want, overrideName(key), key)
	}
}

func TestManifestDeclsInvalidJSON(t *testing.T) {
	_, err := manifestDecls("apps/web/package.json", []byte("{"))
	require.ErrorContains(t, err, "apps/web/package.json")
}

func TestSetJSONKeepsFormatting(t *testing.T) {
	src := "{\n\t\"name\": \"x\",\n\t\"dependencies\": {\n\t\t\"@a/b.c\": \"^1.0.0\",\n\t\t\"d\": \"^1.0.0\"\n\t}\n}\n"
	ds, err := manifestDecls("package.json", []byte(src))
	require.NoError(t, err)
	out := []byte(src)
	for _, d := range ds {
		if d.name == "@a/b.c" {
			out, err = setJSON(out, d.path, "^2.0.0")
			require.NoError(t, err)
		}
	}
	require.Equal(
		t,
		"{\n\t\"name\": \"x\",\n\t\"dependencies\": {\n\t\t\"@a/b.c\": \"^2.0.0\",\n\t\t\"d\": \"^1.0.0\"\n\t}\n}\n",
		string(out),
	)
}

func TestYAMLDeclsAndEdit(t *testing.T) {
	src := "# workspace\r\npackages:\r\n  - a\r\ncatalog:\r\n  react: ^18.2.0 # keep\r\n  \"vue\": \"^2.7.0\"\r\ncatalogs:\r\n  old:\r\n    lodash: '4.0.0'\r\noverrides:\r\n  foo@<2: 2.0.0\r\n"
	ds, err := yamlDecls("pnpm-workspace.yaml", []byte(src), true)
	require.NoError(t, err)
	require.Equal(t, map[string]string{"react": "^18.2.0", "vue": "^2.7.0", "lodash": "4.0.0", "foo": "2.0.0"}, names(ds))
	var edits []yamlEdit
	for _, d := range ds {
		edits = append(edits, yamlEdit{pos: *d.at, to: "9.9.9"})
	}
	out, err := editYAML("pnpm-workspace.yaml", []byte(src), edits)
	require.NoError(t, err)
	require.Equal(
		t,
		"# workspace\r\npackages:\r\n  - a\r\ncatalog:\r\n  react: 9.9.9 # keep\r\n  \"vue\": \"9.9.9\"\r\ncatalogs:\r\n  old:\r\n    lodash: '9.9.9'\r\noverrides:\r\n  foo@<2: 9.9.9\r\n",
		string(out),
	)
}
