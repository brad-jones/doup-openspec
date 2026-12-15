package tests

import (
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

func TestDiscovery(t *testing.T) {
	root := t.TempDir()
	client := start(t, root, nil)
	empty, err := client.DiscoverDeps(t.Context())
	require.NoError(t, err)
	require.Equal(t, []sdk.Dependency{}, empty)
	for _, name := range []string{"a", "a/tests", "b", ".git/bad", "vendor/bad"} {
		put(t, root, name+"/go.mod", "module "+name+"\ngo 1.27.5\n")
	}
	require.NoError(t, os.Symlink(filepath.Join(root, "b"), filepath.Join(root, "linked")))
	put(t, root, "go.work", "go 1.27.5\nuse ./a\n")
	put(t, root, "sub/go.work", "go 1.27.5\nuse ../a\n")
	got, err := client.DiscoverDeps(t.Context())
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Len(t, got[0].Occurrences, 5)
	require.Equal(t, "a/tests/go.mod", got[0].Occurrences[1].ManifestPath)
	again, err := client.DiscoverDeps(t.Context())
	require.NoError(t, err)
	require.Equal(t, got, again)
	require.Equal(t, "module a\ngo 1.27.5\n", read(t, root, "a/go.mod"))
	for _, bad := range []string{"use ../other", "use ./missing", "use ./linked", "replace invalid"} {
		put(t, root, "go.work", bad+"\n")
		_, err = client.DiscoverDeps(t.Context())
		require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
		require.ErrorContains(t, err, "go.work")
	}
	put(t, root, "go.work", "use ./a\n")
	put(t, root, "a/tests/go.mod", "require (\n")
	_, err = client.DiscoverDeps(t.Context())
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
	require.ErrorContains(t, err, "a/tests/go.mod")
}
