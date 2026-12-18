package src

import (
	"strconv"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenario: "Fingerprint parts".
func TestFingerprintParts(t *testing.T) {
	f := NewFingerprint(digestA, map[string]any{"a": "b"}, digestB, nil)
	assert.Regexp(t,
		`^host=2,platform=aaaaaaaa,platform-with=[0-9a-f]{8},ecosystem=bbbbbbbb,ecosystem-with=[0-9a-f]{8}$`,
		f.String())
	assert.NotContains(t, f.String(), " ")
	assert.NotEqual(t, f.PlatformWith, f.EcosystemWith)
}

func TestFingerprintOfALocalImageIDOrAnythingElse(t *testing.T) {
	assert.Equal(t, "aaaaaaaa", NewFingerprint(digestA, nil, digestA, nil).Platform)
	odd := NewFingerprint("not a digest", nil, "sha256:xyz", nil)
	assert.Regexp(t, `^[0-9a-f]{8}$`, odd.Platform)
	assert.Regexp(t, `^[0-9a-f]{8}$`, odd.Ecosystem)
}

// Scenario: "Rotated secret". The hash is of the literal `with`, so a secret's value never reaches it.
func TestWithHashKeepsReferencesUnresolved(t *testing.T) {
	literal := map[string]any{"github_token": "${secret:github_token}", "url": "${env:API_URL}"}
	assert.Equal(t, hashWith(literal), hashWith(map[string]any{
		"url": "${env:API_URL}", "github_token": "${secret:github_token}",
	}))
	assert.NotEqual(t, hashWith(literal), hashWith(map[string]any{"github_token": "ghp_rotated", "url": "x"}))
}

// Scenario: "Reordered keys".
func TestWithHashIgnoresKeyOrder(t *testing.T) {
	a := map[string]any{"b": 1.0, "a": true, "c": "x"}
	b := map[string]any{"c": "x", "a": true, "b": 1.0}
	assert.Equal(t, hashWith(a), hashWith(b))
	assert.NotEqual(t, hashWith(a), hashWith(map[string]any{"b": 2.0, "a": true, "c": "x"}))
	assert.Equal(t, hashWith(nil), hashWith(map[string]any{}), "no with is an empty one")
}

func TestChangesSinceItself(t *testing.T) {
	f := NewFingerprint(digestA, nil, digestB, map[string]any{"a": "b"})
	assert.Empty(t, f.ChangesSince(f.String()))
}

func TestChangesSinceListsWhatChanged(t *testing.T) {
	f := NewFingerprint(digestA, nil, digestB, nil)
	old := Fingerprint{
		Host: 0, Platform: f.Platform, PlatformWith: "00000000", Ecosystem: f.Ecosystem,
		EcosystemWith: f.EcosystemWith,
	}
	assert.Equal(t, []DoupChange{ChangeHost, ChangePlatformWith}, f.ChangesSince(old.String()))
}

func TestPairIsRecordedButNotCompared(t *testing.T) {
	f := NewFingerprint(digestA, nil, digestB, nil)
	assert.Equal(t, f.String(), f.WithPair(0).String())
	paired := f.WithPair(12).String()
	assert.Equal(t, f.String()+",pair=12", paired)
	assert.Equal(t, int64(12), PairOf(paired))
	assert.Equal(t, int64(0), PairOf(f.String()))
	assert.Empty(t, f.ChangesSince(paired))
}

// Scenario: "Unknown part".
func TestChangesSinceIgnoresUnknownParts(t *testing.T) {
	f := NewFingerprint(digestA, nil, digestB, nil)
	assert.Empty(t, f.ChangesSince(f.String()+",extra=1"))
}

func TestChangesSinceCountsAMissingPart(t *testing.T) {
	f := NewFingerprint(digestA, nil, digestB, nil)
	recorded := "host=" + strconv.Itoa(
		HostRevision,
	) + ",platform=" + f.Platform + ",platform-with=" + f.PlatformWith + ",ecosystem=" + f.Ecosystem
	assert.Equal(t, []DoupChange{ChangeEcosystemWith}, f.ChangesSince(recorded))
}

// Scenario: "Empty fingerprint".
func TestChangesSinceAnEmptyFingerprint(t *testing.T) {
	f := NewFingerprint(digestA, nil, digestB, nil)
	assert.Equal(t, []DoupChange{ChangeUnrecorded}, f.ChangesSince(""))
	assert.Equal(t, []DoupChange{ChangeUnrecorded}, f.ChangesSince("made-by-someone-else"))
}

func TestLiteralWithMergesTheSharedWith(t *testing.T) {
	literal, err := doupconfig.FromYAML[doupconfig.DoupRepoConfigFile]([]byte(`
with: { github_token: "${secret:github_token}", shared: a }
platform: { use: github, with: { shared: b } }
ecosystems: [{ use: bun }, { id: other, use: bun, with: { url: "${env:URL}" } }]
`))
	require.NoError(t, err)

	assert.Equal(t, map[string]any{"github_token": "${secret:github_token}", "shared": "b"},
		literalWith(literal, "github"))
	assert.Equal(t, map[string]any{"github_token": "${secret:github_token}", "shared": "a", "url": "${env:URL}"},
		literalWith(literal, "other"))
	assert.Empty(t, literalWith(literal, "missing"))
}

// A config built from env vars alone has no file, so its `with` hashes as empty.
func TestLiteralWithOfAConfigWithoutAFile(t *testing.T) {
	assert.Empty(t, literalWith(nil, "github"))
	assert.Equal(t, hashWith(nil), hashWith(literalWith(nil, "github")))
}
