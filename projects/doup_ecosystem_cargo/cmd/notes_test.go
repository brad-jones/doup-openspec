package main

import (
	"context"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func groupOf(t *testing.T, p *plugin, name string) *group {
	t.Helper()
	s, err := p.scan(context.Background())
	require.NoError(t, err)
	g := s.groupNamed(name)
	require.NotNil(t, g)
	return g
}

func (s *scan) groupNamed(name string) *group {
	for _, g := range s.groups {
		if g.name == name {
			return g
		}
	}
	return nil
}

func TestNotesOneEntryPerEligibleVersion(t *testing.T) {
	reg := newRegistry(t, map[string]string{
		"/se/rd/serde": indexBody("1.0.100", "1.0.101", "1.0.102!", "1.0.103", "1.0.104", "2.0.0-rc.1"),
	})
	p, dir := clientFor(t, reg, nil)
	put(t, dir, "Cargo.toml", "[dependencies]\nserde = \"1\"\n")
	put(t, dir, "Cargo.lock", lockWith("serde@1.0.100"))
	notes, err := p.notes(t.Context(), groupOf(t, p, "serde"), "1.0.103")
	require.NoError(t, err)
	assert.Equal(t, []sdk.EcosystemReleaseNote{
		{Version: "1.0.101", URL: "https://crates.io/crates/serde/1.0.101"},
		{Version: "1.0.103", URL: "https://crates.io/crates/serde/1.0.103"},
	}, notes)
}

func TestNotesRegistryFailure(t *testing.T) {
	p, dir := clientFor(t, newRegistry(t, map[string]string{"/se/rd/serde": "503"}), nil)
	put(t, dir, "Cargo.toml", "[dependencies]\nserde = \"1\"\n")
	_, err := p.notes(t.Context(), groupOf(t, p, "serde"), "1.0.103")
	assert.ErrorIs(t, err, sdk.ErrHTTP)
}

func TestNotesAlternateRegistryLinksToItsIndex(t *testing.T) {
	corp := newRegistry(t, map[string]string{"/in/te/internal": indexBody("1.0.0", "1.1.0")})
	p, dir := clientFor(t, newRegistry(t, nil), map[string]string{"CARGO_REGISTRIES_CORP_INDEX": "sparse+" + corp.URL})
	put(t, dir, "Cargo.toml", "[dependencies]\ninternal = { version = \"1.0.0\", registry = \"corp\" }\n")
	notes, err := p.notes(t.Context(), groupOf(t, p, "internal"), "1.1.0")
	require.NoError(t, err)
	require.Len(t, notes, 1)
	assert.Equal(t, corp.URL+"/in/te/internal", notes[0].URL)
	assert.Nil(t, notes[0].Body)
}

func TestSources(t *testing.T) {
	for name, tc := range map[string]struct {
		body, repo string
		want       bool
	}{
		"github":     {`{"crate":{"repository":"https://github.com/serde-rs/serde"}}`, "https://github.com/serde-rs/serde", true},
		"gitlab":     {`{"crate":{"repository":"https://gitlab.com/acme/x"}}`, "", false},
		"none":       {`{"crate":{"repository":null}}`, "", false},
		"not a url":  {`{"crate":{"repository":"git@github.com:a/b"}}`, "", false},
		"enterprise": {`{"crate":{"repository":"https://ghe.example.com/a/b"}}`, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			p, dir := clientFor(t, newRegistry(t, map[string]string{"/api/v1/crates/serde": tc.body}), nil)
			put(t, dir, "Cargo.toml", "[dependencies]\nserde = \"1\"\n")
			sources, err := p.sources(t.Context(), groupOf(t, p, "serde"), []string{"1.0.101"})
			require.NoError(t, err)
			if !tc.want {
				assert.Empty(t, sources)
				assert.NotNil(t, sources)
				return
			}
			assert.Equal(t, []sdk.ReleaseSource{{
				Notes:    "github",
				Source:   map[string]any{"repository": tc.repo, "tagPrefixes": []string{"serde", ""}},
				Versions: []string{"1.0.101"},
			}}, sources)
		})
	}
}

func TestSourcesFailures(t *testing.T) {
	p, dir := clientFor(
		t,
		newRegistry(t, map[string]string{"/api/v1/crates/serde": "503", "/api/v1/crates/rand": "[]"}),
		nil,
	)
	put(t, dir, "Cargo.toml", "[dependencies]\nserde = \"1\"\nrand = \"1\"\nunknown = \"1\"\n")
	_, err := p.sources(t.Context(), groupOf(t, p, "serde"), []string{"1.0.1"})
	assert.ErrorIs(t, err, sdk.ErrHTTP)
	_, err = p.sources(t.Context(), groupOf(t, p, "rand"), []string{"1.0.1"})
	assert.ErrorIs(t, err, sdk.ErrInvalidResponse)
	sources, err := p.sources(t.Context(), groupOf(t, p, "unknown"), []string{"1.0.1"})
	require.NoError(t, err)
	assert.Empty(t, sources)
}

func TestSourcesNoneForAlternateRegistries(t *testing.T) {
	p, dir := newPlugin(t, map[string]string{"CARGO_REGISTRIES_CORP_INDEX": "sparse+https://corp.example/index"})
	put(t, dir, "Cargo.toml", "[dependencies]\ninternal = { version = \"1\", registry = \"corp\" }\n")
	sources, err := p.sources(t.Context(), groupOf(t, p, "internal"), []string{"1.0.1"})
	require.NoError(t, err)
	assert.Empty(t, sources)
}
