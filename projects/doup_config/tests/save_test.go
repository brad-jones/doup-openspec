package tests

import (
	"path/filepath"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const commentedRepoYAML = `# The repo's config.
$schema: ./schema.json

platform:
  use: github # the platform

ecosystems:
  # Rust
  - use: cargo@^1
`

func TestSaveKeepsTheCommentsOfAYAMLFile(t *testing.T) {
	file := write(t, t.TempDir(), "doup.yaml", commentedRepoYAML)
	config, err := doupconfig.FromFile[repo](file)
	require.NoError(t, err)

	config.Platform.Use = "gitlab"
	config.Ecosystems = append(config.Ecosystems, doupconfig.DoupRepoPlugin{
		ID: "npm-app", Use: "npm@^2", With: map[string]any{"a": "${secret:b}"},
	})
	require.NoError(t, config.Save())

	assert.Equal(t, `# The repo's config.
$schema: ./schema.json
platform:
  use: gitlab # the platform
ecosystems:
  # Rust
  - use: cargo@^1
  - id: npm-app
    use: npm@^2
    with:
      a: ${secret:b}
`, read(t, file))

	reread, err := doupconfig.FromFile[repo](file)
	require.NoError(t, err)
	assertSameConfig(t, config, reread)
}

// Scenario: "Quoted boolean".
func TestSaveDropsTheQuotingOfAValueSavedAsAnotherType(t *testing.T) {
	file := write(t, t.TempDir(), "doup.yaml", `# The repo's config.
platform:
  use: github # the platform
ecosystems:
  # Rust
  - use: cargo@^1
    network: "false" # offline
`)
	config, err := doupconfig.FromFile[repo](file)
	require.NoError(t, err)

	config.Ecosystems = append(config.Ecosystems, doupconfig.DoupRepoPlugin{Use: "npm@^2"})
	require.NoError(t, config.Save())

	assert.Equal(t, `# The repo's config.
platform:
  use: github # the platform
ecosystems:
  # Rust
  - use: cargo@^1
    network: false # offline
  - use: npm@^2
`, read(t, file))
	reread, err := doupconfig.FromFile[repo](file)
	require.NoError(t, err)
	assertSameConfig(t, config, reread)
}

// removedSecond loads a doup.yaml with a comment above each of three ecosystems, the first with network, removes the
// second from its literal view & saves it, returning the saved file.
func removedSecond(t *testing.T, network string) string {
	t.Helper()
	first := "  # Go\n  - use: go@^0.1 # go's\n"
	if network != "" {
		first += "    network: " + network + "\n"
	}
	file := write(t, t.TempDir(), "doup.yaml", "# The repo's config.\nplatform:\n  use: github\necosystems:\n"+
		first+"  # Bun\n  - use: bun@^0.1 # bun's\n  # npm\n  - use: npm@^0.1 # npm's\n")
	config, err := doupconfig.FromFile[repo](file)
	require.NoError(t, err)

	config.Ecosystems = append(config.Ecosystems[:1], config.Ecosystems[2:]...)
	require.NoError(t, config.Save())

	reread, err := doupconfig.FromFile[repo](file)
	require.NoError(t, err)
	assertSameConfig(t, config, reread)
	return read(t, file)
}

// Scenario: "Item removed from a list".
func TestSaveRemovesAnItemWithItsComments(t *testing.T) {
	assert.Equal(t, "# The repo's config.\nplatform:\n  use: github\necosystems:\n"+
		"  # Go\n  - use: go@^0.1 # go's\n  # npm\n  - use: npm@^0.1 # npm's\n",
		removedSecond(t, ""))
}

// Scenario: "Item removed before one saved in another form".
func TestSaveRemovesAnItemBeforeOneSavedInAnotherForm(t *testing.T) {
	assert.Equal(t, "# The repo's config.\nplatform:\n  use: github\necosystems:\n"+
		"  # Go\n  - use: go@^0.1 # go's\n    network: {}\n  # npm\n  - use: npm@^0.1 # npm's\n",
		removedSecond(t, "true"))
}

// Scenario: "Item removed before one with a quoted boolean".
func TestSaveRemovesAnItemBeforeOneWithAQuotedBoolean(t *testing.T) {
	assert.Equal(t, "# The repo's config.\nplatform:\n  use: github\necosystems:\n"+
		"  # Go\n  - use: go@^0.1 # go's\n    network: false\n  # npm\n  - use: npm@^0.1 # npm's\n",
		removedSecond(t, `"false"`))
}

func TestSaveWritesYAMLBackToAYAMLFileAndJSONToAJSONFile(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"doup.yml":  "platform:\n  use: github\necosystems:\n  - use: cargo\n",
		"doup.json": `{"platform": {"use": "github"}, "ecosystems": [{"use": "cargo"}]}`,
	} {
		file := write(t, dir, name, content)
		config, err := doupconfig.FromFile[repo](file)
		require.NoError(t, err)
		config.Platform.Use = "gitlab"
		require.NoError(t, config.Save())

		saved := read(t, file)
		if name == "doup.json" {
			assert.JSONEq(t, `{"platform": {"use": "gitlab"}, "ecosystems": [{"use": "cargo"}]}`, saved)
		} else {
			assert.Equal(t, "platform:\n  use: gitlab\necosystems:\n  - use: cargo\n", saved)
		}
		reread, err := doupconfig.FromFile[repo](file)
		require.NoError(t, err)
		assertSameConfig(t, config, reread)
	}
}

func TestToFileWritesAFreshFile(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "doup.yaml", commentedRepoYAML)
	config, err := doupconfig.FromFile[repo](file)
	require.NoError(t, err)
	require.NoError(t, config.ToFile(filepath.Join(dir, "copy.yaml")))
	assert.Equal(t, "$schema: ./schema.json\nplatform:\n  use: github\necosystems:\n  - use: cargo@^1\n",
		read(t, filepath.Join(dir, "copy.yaml")))
}

func TestToFileRejectsAnUnsupportedExtension(t *testing.T) {
	config, err := doupconfig.FromYAML[repo]([]byte(commentedRepoYAML))
	require.NoError(t, err)
	err = config.ToFile(filepath.Join(t.TempDir(), "doup.toml"))
	var unsupported *doupconfig.UnsupportedExtensionError
	assert.ErrorAs(t, err, &unsupported)
	assert.ErrorIs(t, config.Save(), doupconfig.ErrNoSource)
}
