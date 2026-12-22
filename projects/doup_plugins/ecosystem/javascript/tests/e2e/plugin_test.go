package e2e

import (
	"context"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

func TestInvalidConfig(t *testing.T) {
	c := start(t, t.TempDir(), nil, "NODE_IMAGE=NOT AN IMAGE", "GITHUB_TOKEN=bad token")
	ctx := t.Context()
	doc, err := c.Discover(ctx)
	require.NoError(t, err)
	require.JSONEq(t, sdk.EcosystemDocumentJSON, string(doc))
	dep := sdk.Dependency{Name: "x", Occurrences: []sdk.Occurrence{}}
	_, a := c.DiscoverDeps(ctx)
	_, b := c.LookupVersions(ctx, sdk.LookupVersionsParams{Dependency: dep})
	_, d := c.FetchReleaseNotes(ctx, sdk.EcosystemFetchReleaseNotesParams{Dependency: dep})
	e := c.ApplyUpdates(ctx, sdk.ApplyUpdatesParams{Dependency: dep})
	for _, err := range []error{a, b, d, e} {
		require.ErrorIs(t, err, sdk.ErrInvalidConfig)
		require.Contains(t, err.Error(), "NODE_IMAGE")
		require.NotContains(t, err.Error(), "NOT AN IMAGE")
	}
}

func TestDiscoverLookupAndNotes(t *testing.T) {
	srv := registry(t, map[string]string{
		"ms": `{"dist-tags":{"latest":"2.2.0"},"versions":{"2.1.0":{},"2.1.3":{},"2.2.0":{"repository":{"url":"git+https://github.com/vercel/ms.git"}}},"repository":"vercel/ms"}`,
	})
	root := t.TempDir()
	put(t, root, ".npmrc", "registry="+srv.URL+"\n")
	put(t, root, "package.json", `{"dependencies":{"ms":"^2.1.0"}}`)
	put(t, root, "package-lock.json", `{"lockfileVersion":3,"packages":{"node_modules/ms":{"version":"2.1.0"}}}`)
	c := start(t, root, nil)
	ctx := t.Context()
	d := dependency(t, c, "ms")
	require.Equal(t, "2.1.0", d.CurrentVersion)
	require.Equal(t, "package-lock.json", *d.Occurrences[0].LockPath)

	v, err := c.LookupVersions(ctx, sdk.LookupVersionsParams{Dependency: d})
	require.NoError(t, err)
	require.Equal(t, "2.2.0", v.Next)
	require.Nil(t, v.Latest)

	notes, err := c.FetchReleaseNotes(ctx, sdk.EcosystemFetchReleaseNotesParams{Dependency: d, To: "2.2.0"})
	require.NoError(t, err)
	require.Len(t, notes, 2)
	require.Nil(t, notes[0].Body)

	sources, err := c.ResolveSources(ctx, sdk.ResolveSourcesParams{Dependency: d, Versions: []string{"2.1.3", "2.2.0"}})
	require.NoError(t, err)
	require.Len(t, sources, 1)
	require.Equal(t, "github", sources[0].Notes)
	require.Equal(t, "git+https://github.com/vercel/ms.git", sources[0].Source["repository"])
}

func TestApplyThroughTheProtocol(t *testing.T) {
	root := t.TempDir()
	put(t, root, "package.json", "{\n\t\"dependencies\": {\n\t\t\"ms\": \"^2.1.0\"\n\t}\n}\n")
	put(t, root, "yarn.lock", "# yarn lockfile v1\n")
	var seen sdk.RunRequest
	run := func(_ context.Context, r sdk.RunRequest) (sdk.RunOutput, error) {
		seen = r
		return sdk.RunOutput{}, nil
	}
	c := start(t, root, run)
	d := dependency(t, c, "ms")
	require.NoError(t, c.ApplyUpdates(t.Context(), sdk.ApplyUpdatesParams{Dependency: d, To: "3.0.0"}))
	require.Equal(t, "{\n\t\"dependencies\": {\n\t\t\"ms\": \"^3.0.0\"\n\t}\n}\n", read(t, root, "package.json"))
	require.Equal(
		t,
		[]string{"corepack", "yarn", "install", "--ignore-scripts", "--ignore-engines", "--non-interactive"},
		seen.Command,
	)
	require.Equal(t, "/workspace", *seen.WorkingDir)
}
