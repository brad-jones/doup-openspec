package main

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

func fixture(t *testing.T, files map[string]string) *index {
	t.Helper()
	root := fstest.MapFS{}
	for file, text := range files {
		root[file] = &fstest.MapFile{Data: []byte(text)}
	}
	idx, err := discover(t.Context(), root, publicProxy)
	require.NoError(t, err)
	return idx
}

func TestGroup(t *testing.T) {
	idx := fixture(t, map[string]string{
		"go.work": "go 1.27.5\nuse ./a\nreplace x.org/x v1.0.0 => x.org/fork v1.1.0\n",
		"a/go.mod": `module a
go 1.26.2
toolchain go1.27.3
require (
 x.org/x v1.0.0
 x.org/d v1.10.0
 x.org/tools v1.0.0 // indirect
 x.org/tools/sub v1.0.0 // indirect
 b v0.0.0-00010101000000-000000000000
)
replace b => ../b
tool x.org/tools/sub/cmd/foo
`,
		"b/go.mod": "module b\ntoolchain default\nrequire x.org/d v1.9.0 // indirect\n",
		"b/go.sum": "x.org/d v1.8.0 h1:fake\nx.org/d v1.9.0/go.mod h1:fake\n",
		"a/go.sum": "x.org/x v1.0.0 h1:fake\nx.org/d v1.9.0 h1:fake\n",
	})
	g := idx.groups
	require.Len(t, g, 5)
	require.Nil(t, g["x.org/x"])
	require.Nil(t, g["b"])
	require.Nil(t, g["x.org/tools"])
	require.Equal(t, "v1.1.0", g["x.org/fork"].CurrentVersion)
	require.Equal(t, "v1.0.0", g["x.org/tools/sub"].CurrentVersion)
	require.Equal(t, "v1.9.0", g["x.org/d"].CurrentVersion)
	require.Len(t, g["x.org/d"].Occurrences, 2)
	require.Equal(t, "b/go.sum", *g["x.org/d"].Occurrences[1].LockPath)
	require.Equal(t, "v1.9.0", *g["x.org/d"].Occurrences[1].LockedVersion)
	require.Nil(t, g["x.org/d"].Occurrences[0].LockPath)
	require.Nil(t, g["x.org/d"].Occurrences[0].LockedVersion)
	require.Nil(t, g["go"].Occurrences[0].LockPath)
	require.Equal(t, "1.26.2", g["go"].CurrentVersion)
	require.Equal(t, "1.27.3", g["toolchain"].CurrentVersion)
	require.Equal(t, "go1.27.3", g["toolchain"].Occurrences[0].CurrentVersion)
}
