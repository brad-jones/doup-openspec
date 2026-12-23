package tests

import (
	"os"
	"strings"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const minimalRepoYAML = "platform: { use: github }\necosystems: [{ use: bun }]\n"

// loadRepoText loads a repo config file holding text, with env overrides for the repo at index 0.
func loadRepoText(t *testing.T, text string, kvs ...string) (*doupconfig.Loaded[repo], string) {
	t.Helper()
	dir := t.TempDir()
	file := write(t, dir, "doup.yaml", text)
	loaded, err := doupconfig.Load[repo](doupconfig.WithStartDir(dir),
		doupconfig.WithEnvScope(doupconfig.RepoEnvPrefix(0)), doupconfig.WithEnviron(env(kvs...)))
	require.NoError(t, err)
	return loaded, file
}

// The scenarios of the "Pull request limits" requirement.
func TestPullRequestLimits(t *testing.T) {
	t.Run("Defaults filled in", func(t *testing.T) {
		loaded, _ := loadRepoText(t, minimalRepoYAML)
		require.NotNil(t, loaded.Merged.PullRequests.MaxOpenLimit)
		require.NotNil(t, loaded.Merged.PullRequests.MaxNewPerHourLimit)
		assert.Equal(t, 10, *loaded.Merged.PullRequests.MaxOpenLimit)
		assert.Equal(t, 0, *loaded.Merged.PullRequests.MaxNewPerHourLimit)
		assert.True(t, loaded.File.PullRequests.IsZero(), "the literal view is exactly what is in the file")
		assert.Equal(t, doupconfig.DefaultMaxOpen, loaded.File.PullRequests.MaxOpen())
		assert.Equal(t, doupconfig.DefaultMaxNewPerHour, loaded.File.PullRequests.MaxNewPerHour())
	})

	t.Run("One limit set", func(t *testing.T) {
		loaded, _ := loadRepoText(t, minimalRepoYAML+"pull_requests: { max_new_per_hour: 2 }\n")
		assert.Equal(t, 10, loaded.Merged.PullRequests.MaxOpen())
		assert.Equal(t, 2, loaded.Merged.PullRequests.MaxNewPerHour())
		assert.Nil(t, loaded.File.PullRequests.MaxOpenLimit)
	})

	t.Run("Turned off", func(t *testing.T) {
		loaded, _ := loadRepoText(t, minimalRepoYAML+"pull_requests: { max_open: 0 }\n")
		assert.Equal(t, 0, loaded.Merged.PullRequests.MaxOpen())
		assert.Equal(t, 0, loaded.File.PullRequests.MaxOpen(), "0 is kept, not filled with the default")
	})

	t.Run("Set from the env", func(t *testing.T) {
		loaded, _ := loadRepoText(t, minimalRepoYAML, "DOUP_REPO_PULL_REQUESTS__MAX_OPEN", "5")
		assert.Equal(t, 5, loaded.Merged.PullRequests.MaxOpen())
		assert.Equal(t, 10, loaded.File.PullRequests.MaxOpen(), "env overrides aren't in the literal view")

		loaded, _ = loadRepoText(t, minimalRepoYAML, "DOUP_REPO_0_PULL_REQUESTS__MAX_NEW_PER_HOUR", "3")
		assert.Equal(t, 3, loaded.Merged.PullRequests.MaxNewPerHour(), "a scoped override sets one repo's limit")
	})

	for name, tc := range map[string]struct{ text, pointer string }{
		"Negative rejected":    {"pull_requests: { max_open: -1 }\n", "/pull_requests/max_open"},
		"Unknown key rejected": {"pull_requests: { max_hourly: 2 }\n", "/pull_requests/max_hourly"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, "doup.yaml", minimalRepoYAML+tc.text)
			_, err := doupconfig.Load[repo](doupconfig.WithStartDir(dir), doupconfig.WithEnviron(env()))
			var schemaErr *doupconfig.SchemaError
			require.ErrorAs(t, err, &schemaErr)
			assert.Equal(t, tc.pointer, schemaErr.Pointer)
		})
	}
}

// Saving a loaded config never writes the limits' defaults into the file, & keeps a limit set to 0.
func TestPullRequestLimitsRoundTrip(t *testing.T) {
	loaded, file := loadRepoText(t, minimalRepoYAML)
	loaded.File.Platform.Use = "gitlab"
	require.NoError(t, loaded.File.Save())
	saved, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.NotContains(t, string(saved), "pull_requests")
	assert.Contains(t, string(saved), "gitlab")

	loaded, file = loadRepoText(t, minimalRepoYAML+"pull_requests:\n  max_open: 0\n")
	loaded.File.Platform.Use = "gitlab"
	require.NoError(t, loaded.File.Save())
	saved, err = os.ReadFile(file)
	require.NoError(t, err)
	assert.True(t, strings.Contains(string(saved), "max_open: 0"), string(saved))
	assert.NotContains(t, string(saved), "max_new_per_hour")
}
