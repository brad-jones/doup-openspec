package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validContent() doupplugin.PullRequestContent {
	return doupplugin.PullRequestContent{
		BaseBranch: "main", Title: "chore(deps): bump serde", Body: "Bumps serde.", Version: "1.4.0", Fingerprint: "abc123",
	}
}

func TestCheckContentAcceptsValidContent(t *testing.T) {
	require.NoError(t, checkContent("doup/cargo/serde", true, validContent()))
	require.NoError(t, checkContent("", false, validContent()))
}

func TestCheckContentRejects(t *testing.T) {
	for name, tc := range map[string]struct {
		head   string
		modify func(*doupplugin.PullRequestContent)
		names  string
	}{
		"blank head":            {head: " ", names: "head branch"},
		"blank base":            {modify: func(c *doupplugin.PullRequestContent) { c.BaseBranch = "" }, names: "base branch"},
		"blank title":           {modify: func(c *doupplugin.PullRequestContent) { c.Title = " " }, names: "title"},
		"version with a space":  {modify: func(c *doupplugin.PullRequestContent) { c.Version = "1.4.0 beta" }, names: "version"},
		"empty version":         {modify: func(c *doupplugin.PullRequestContent) { c.Version = "" }, names: "version"},
		"fingerprint with -->":  {modify: func(c *doupplugin.PullRequestContent) { c.Fingerprint = "a-->b" }, names: "fingerprint"},
		"fingerprint with tabs": {modify: func(c *doupplugin.PullRequestContent) { c.Fingerprint = "a\tb" }, names: "fingerprint"},
	} {
		t.Run(name, func(t *testing.T) {
			content := validContent()
			if tc.modify != nil {
				tc.modify(&content)
			}
			head := tc.head
			if head == "" {
				head = "doup/cargo/serde"
			}
			err := checkContent(head, true, content)
			require.ErrorIs(t, err, doupplugin.ErrInvalidInput)
			var rpcErr *doupjsonrpc.Error
			require.ErrorAs(t, err, &rpcErr)
			assert.Contains(t, rpcErr.Message, tc.names)
		})
	}
}

func TestPrBodyPutsMarkersFirst(t *testing.T) {
	body := prBody(validContent())
	assert.Equal(t, "<!-- doup:version=1.4.0 -->\n<!-- doup:fingerprint=abc123 -->\n\nBumps serde.", body)
}

func TestPrBodyWithABlankBody(t *testing.T) {
	content := validContent()
	content.Body = "  \n"
	assert.Equal(t, "<!-- doup:version=1.4.0 -->\n<!-- doup:fingerprint=abc123 -->", prBody(content))
}

func TestPrBodyLongBodyKeepsBothMarkers(t *testing.T) {
	content := validContent()
	content.Body = strings.Repeat("a", 100_000)
	body := prBody(content)
	assert.Equal(t, maxBodyRunes, utf8.RuneCountInString(body))
	assert.True(t, strings.HasPrefix(body, "<!-- doup:version=1.4.0 -->\n<!-- doup:fingerprint=abc123 -->\n\naaa"))
	assert.True(t, strings.HasSuffix(body, truncatedNote))
	assert.Equal(t, "1.4.0", readMarker(body, versionKey))
	assert.Equal(t, "abc123", readMarker(body, fingerprintKey))
}

func TestTruncateMultiByteRunes(t *testing.T) {
	text := truncate(strings.Repeat("é", 70_000))
	assert.True(t, utf8.ValidString(text))
	assert.Equal(t, maxBodyRunes, utf8.RuneCountInString(text))
	assert.True(t, strings.HasSuffix(text, truncatedNote))
}

func TestTruncateLeavesShortTextAlone(t *testing.T) {
	text := strings.Repeat("é", maxBodyRunes)
	assert.Equal(t, text, truncate(text))
}
