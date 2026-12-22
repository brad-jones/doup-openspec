package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func notesRegistry(t *testing.T, name string, doc map[string]any) *plugin {
	t.Helper()
	srv, _ := registry(t, map[string]any{name: doc})
	return newPlugin(t, writeTree(t, map[string]string{".npmrc": "registry=" + srv.URL + "\n"}), nil, nil)
}

func TestFetchReleaseNotesListsPublishedVersions(t *testing.T) {
	doc := versionsDoc("1.4.0", map[string]any{
		"1.2.3": map[string]any{}, "1.3.0": map[string]any{}, "1.3.5": map[string]any{"deprecated": "x"},
		"1.4.0": map[string]any{}, "2.0.0-beta.1": map[string]any{},
	})
	p := notesRegistry(t, "serde", doc)
	d := dep("serde", nil, "1.2.3", occ("package.json", "^1.2.3", nil))
	regs, err := loadRegistries(p.root, noEnv)
	require.NoError(t, err)
	d.Registry = registryKey(regs.def)
	got, err := p.notes(t.Context(), d, "1.4.0")
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, "1.3.0", got[0].Version)
	require.Equal(t, "1.4.0", got[1].Version)
	require.Nil(t, got[0].Body)
	require.Contains(t, got[0].URL, "/serde/1.3.0")
}

func TestVersionURLForNpmjs(t *testing.T) {
	require.Equal(t, "https://www.npmjs.com/package/@a/b/v/1.0.0", versionURL(defaultRegistry, "@a/b", "1.0.0"))
}

func TestResolveSources(t *testing.T) {
	doc := versionsDoc("1.3.0", map[string]any{
		"1.3.0": map[string]any{
			"repository": map[string]any{
				"type":      "git",
				"url":       "git+https://github.com/acme/mono.git",
				"directory": "packages/pkg",
			},
		},
	})
	p := notesRegistry(t, "@scope/pkg", doc)
	regs, err := loadRegistries(p.root, noEnv)
	require.NoError(t, err)
	d := dep("@scope/pkg", registryKey(regs.def), "1.2.3")
	got, err := p.resolve(t.Context(), d, []string{"1.3.0"})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "github", got[0].Notes)
	require.Equal(t, map[string]any{
		"repository":  "git+https://github.com/acme/mono.git",
		"directory":   "packages/pkg",
		"tagPrefixes": []string{"@scope/pkg", "pkg", ""},
	}, got[0].Source)
	require.Equal(t, []string{"1.3.0"}, got[0].Versions)
}

func TestParseRepository(t *testing.T) {
	for in, want := range map[string]bool{
		`"github:acme/foo"`: true, `"acme/foo"`: true, `"https://gitlab.com/acme/foo"`: false,
		`{"url":"git@github.com:acme/foo.git"}`: true, `null`: false, `{"url":"https://example.com/x"}`: false,
	} {
		_, ok := parseRepository([]byte(in))
		require.Equal(t, want, ok, in)
	}
	require.Equal(t, []string{"left-pad", ""}, tagPrefixes("left-pad"))
}
