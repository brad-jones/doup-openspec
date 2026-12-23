package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

const (
	githubImage = "ghcr.io/brad-jones/doup-openspec/platform-github"
	goImage     = "ghcr.io/brad-jones/doup-openspec/ecosystem-go"
	digestA     = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	digestB     = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func renderLock(profile colorprofile.Profile, report *doupcore.LockReport) string {
	var buf bytes.Buffer
	writeLockReport(&buf, profile, &secrets{}, report)
	return buf.String()
}

// Scenario: "First lock".
func TestLockLocksFromTheCurrentDirectory(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "lock")
	require.Equal(t, 0, r.code, r.stderr) // Scenario: "Success".
	require.NotNil(t, r.lock)
	assert.Empty(t, r.lock.StartDir)
	assert.Empty(t, r.lock.Upgrade)
	assert.False(t, r.lock.UpgradeAll)
	assert.NotNil(t, r.lock.Logger)
	assert.Nil(t, r.lock.Registry, "core builds the client with the docker config's credentials")
}

// Scenario: "Given directory".
func TestLockLocksFromTheGivenDirectory(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "lock", "--dir", "../app/src")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "../app/src", r.lock.StartDir)
}

// Scenario: "Upgrade every plugin".
func TestLockUpgradesEveryPlugin(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "lock", "--upgrade")
	require.Equal(t, 0, r.code, r.stderr)
	assert.True(t, r.lock.UpgradeAll)
	assert.Empty(t, r.lock.Upgrade)
}

// Scenario: "Upgrade one plugin".
func TestLockUpgradesTheNamedPlugins(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "lock", "--upgrade", "go", "github")
	require.Equal(t, 0, r.code, r.stderr)
	assert.False(t, r.lock.UpgradeAll)
	assert.Equal(t, []string{"go", "github"}, r.lock.Upgrade)
}

// Scenario: "Name without --upgrade".
func TestLockNamesNeedUpgrade(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "lock", "go")
	assert.Equal(t, 1, r.code)
	assert.Nil(t, r.lock, "nothing is resolved or written")
	assert.Contains(t, r.stderr, `invalid argument "go": plugin names are only accepted with --upgrade`)
	assert.Empty(t, r.stdout)

	r = runDoup(t, nil, fakes{}, "lock", "--nope")
	assert.Equal(t, 1, r.code)
	assert.Nil(t, r.lock)
}

// Scenario: "Added, kept & removed".
func TestLockReportShowsChangedPluginsAndRemovedEntries(t *testing.T) {
	report := &doupcore.LockReport{
		Path: "/repo/doup.lock",
		Plugins: []doupcore.LockedPlugin{
			{Name: "github-enterprise", Image: githubImage, Tag: "0.1.1", Digest: digestA, Status: doupcore.LockKept},
			{Name: "go", Image: goImage, Tag: "0.1.1", Digest: digestB, Status: doupcore.LockAdded},
			{Name: "go-tools", Image: goImage, Tag: "latest", Digest: digestB, Status: doupcore.LockUpgraded},
		},
		Removed: []string{"ghcr.io/brad-jones/doup-openspec/ecosystem-bun@^0.1"},
		Written: true,
	}
	// The kept plugin has no line, & its longer name doesn't widen the name column.
	assert.Equal(t, ""+
		"  added     go        "+goImage+":0.1.1@"+digestB+"\n"+
		"  upgraded  go-tools  "+goImage+":latest@"+digestB+"\n"+
		"  removed             ghcr.io/brad-jones/doup-openspec/ecosystem-bun@^0.1\n"+
		"wrote /repo/doup.lock\n",
		renderLock(colorprofile.NoTTY, report))
}

// Scenario: "Upgraded".
func TestLockReportShowsAnUpgradeWithoutKeptPlugins(t *testing.T) {
	report := &doupcore.LockReport{
		Path: "/repo/doup.lock",
		Plugins: []doupcore.LockedPlugin{
			{Name: "github", Image: githubImage, Tag: "0.1.1", Digest: digestA, Status: doupcore.LockKept},
			{Name: "go", Image: goImage, Tag: "0.1.2", Digest: digestB, Status: doupcore.LockUpgraded},
		},
		Written: true,
	}
	assert.Equal(t, ""+
		"  upgraded  go  "+goImage+":0.1.2@"+digestB+"\n"+
		"wrote /repo/doup.lock\n",
		renderLock(colorprofile.NoTTY, report))
}

// Scenario: "Up to date".
func TestLockReportSaysWhenTheLockIsUpToDate(t *testing.T) {
	report := &doupcore.LockReport{
		Path:    "/repo/doup.lock",
		Plugins: []doupcore.LockedPlugin{{Name: "go", Image: goImage, Tag: "0.1.1", Digest: digestB}},
	}
	assert.Equal(t, "/repo/doup.lock is up to date\n", renderLock(colorprofile.NoTTY, report))
}

// Scenario: "Rewritten with every entry kept".
func TestLockReportOfARewriteWithEveryEntryKept(t *testing.T) {
	report := &doupcore.LockReport{
		Path:    "/repo/doup.lock",
		Plugins: []doupcore.LockedPlugin{{Name: "go", Image: goImage, Tag: "0.1.1", Digest: digestB}},
		Written: true,
	}
	assert.Equal(t, "wrote /repo/doup.lock\n", renderLock(colorprofile.NoTTY, report))
}

// keptGo is a report of locking go, whose entry was kept as it was.
func keptGo(context.Context, doupcore.LockOptions) (*doupcore.LockReport, error) {
	return &doupcore.LockReport{
		Path:    "/repo/doup.lock",
		Plugins: []doupcore.LockedPlugin{{Name: "go", Image: goImage, Tag: "0.1.1", Digest: digestB}},
	}, nil
}

// Scenario: "Kept plugins at a verbose log level".
func TestLockReportLeavesKeptPluginsOutWhenVerbose(t *testing.T) {
	r := runDoup(t, nil, fakes{lock: keptGo}, "lock", "-vv")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "/repo/doup.lock is up to date\n", r.stdout)
}

// Scenario: "Upgrade with nothing newer".
func TestLockReportOfAnUpgradeWithNothingNewer(t *testing.T) {
	r := runDoup(t, nil, fakes{lock: keptGo}, "lock", "--upgrade")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "/repo/doup.lock is up to date\n", r.stdout)
}

// Scenario: "Nothing to lock".
func TestLockReportSaysWhenThereIsNothingToLock(t *testing.T) {
	assert.Equal(t, "no plugins to lock\n", renderLock(colorprofile.NoTTY, &doupcore.LockReport{Path: "/repo/doup.lock"}))

	// Removing the last entries still writes the lock.
	report := &doupcore.LockReport{Path: "/repo/doup.lock", Removed: []string{goImage + "@^0.1"}, Written: true}
	assert.Equal(t, "  removed   "+goImage+"@^0.1\nwrote /repo/doup.lock\n", renderLock(colorprofile.NoTTY, report))
}

var ansiCodes = regexp.MustCompile("\x1b\\[[0-9;]*m")

func TestLockReportColoursOnlyAddEmphasis(t *testing.T) {
	report := &doupcore.LockReport{
		Path: "/repo/doup.lock",
		Plugins: []doupcore.LockedPlugin{
			{Name: "github", Image: githubImage, Tag: "0.1.2", Digest: digestA, Status: doupcore.LockUpgraded},
			{Name: "go", Image: goImage, Tag: "0.1.1", Digest: digestB, Status: doupcore.LockAdded},
		},
		Removed: []string{goImage + "@^0.0"},
		Written: true,
	}
	styled := renderLock(colorprofile.ANSI, report)
	assert.NotEqual(t, renderLock(colorprofile.NoTTY, report), styled)
	assert.Equal(t, renderLock(colorprofile.NoTTY, report), ansiCodes.ReplaceAllString(styled, ""))
}

// Scenario: "Quiet".
func TestLockReportIsWrittenWhenQuiet(t *testing.T) {
	r := runDoup(t, nil, fakes{lock: func(_ context.Context, opts doupcore.LockOptions) (*doupcore.LockReport, error) {
		opts.Logger.Error("this is never shown")
		return &doupcore.LockReport{Path: "/repo/doup.lock"}, nil
	}}, "lock", "-qq")
	require.Equal(t, 0, r.code)
	assert.Empty(t, r.stderr)
	assert.Equal(t, "no plugins to lock\n", r.stdout)
}

// Scenarios: "Unknown name", "No tag in range", "Image that doesn't exist" & "Failure".
func TestLockFailuresShowTheirChainWithoutAReport(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"unknown name": {
			err:  &doupcore.UnknownPluginError{Names: []string{"nope"}},
			want: `the repo config has no plugin named "nope"`,
		},
		"no tag in range": {
			err:  &doupcore.NoMatchingTagError{Plugin: "go", Image: goImage, Range: "^9"},
			want: `plugin "go": no tag of ` + goImage + ` is a version in ^9`,
		},
		"registry failure": {
			err: &doupcore.PluginLockError{Plugin: "acme", Err: fmt.Errorf("list tags: %w",
				errors.New("unauthorized: the image may not exist or may not be public"))},
			want: `failed to lock plugin "acme": list tags: unauthorized: the image may not exist or may not be public`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := runDoup(t, nil, fakes{lock: func(context.Context, doupcore.LockOptions) (*doupcore.LockReport, error) {
				return nil, tc.err
			}}, "lock", "--upgrade", "nope")
			assert.Equal(t, 1, r.code)
			assert.Contains(t, r.stderr, tc.want)
			assert.Empty(t, r.stdout)
		})
	}
}

// Scenario: "Ctrl+C while resolving".
func TestLockCancelledExitsNonZero(t *testing.T) {
	r := runDoup(t, nil, fakes{lock: func(context.Context, doupcore.LockOptions) (*doupcore.LockReport, error) {
		return nil, context.Canceled
	}}, "lock")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "context canceled")
	assert.Empty(t, r.stdout)
}
