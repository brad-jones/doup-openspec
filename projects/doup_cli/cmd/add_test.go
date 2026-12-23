package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

func renderAdd(profile colorprofile.Profile, report *doupcore.AddReport) string {
	var buf bytes.Buffer
	writeAddReport(&buf, profile, &secrets{}, report)
	return buf.String()
}

// addedGo is a report of adding go, & locking it beside a kept github, which the report leaves out.
func addedGo(dryRun bool) *doupcore.AddReport {
	return &doupcore.AddReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins: []doupcore.AddedPlugin{
			{Requested: "go", Name: "go", Use: "go@^0.1.7", Status: doupcore.AddAdded},
			{Requested: "npm", Name: "npm", Use: "npm@^2.0", Status: doupcore.AddPresent},
		},
		Written: !dryRun,
		DryRun:  dryRun,
		Lock: &doupcore.LockReport{
			Path: "/repo/doup.lock",
			Plugins: []doupcore.LockedPlugin{
				{Name: "github", Image: githubImage, Tag: "0.1.1", Digest: digestA, Status: doupcore.LockKept},
				{Name: "go", Image: goImage, Tag: "0.1.7", Digest: digestB, Status: doupcore.LockAdded},
			},
			Written: !dryRun,
		},
	}
}

// Scenario: "Add an official plugin".
func TestAddAddsFromTheCurrentDirectory(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "add", "go", "ghcr.io/acme/doup-foo:1.0.0")
	require.Equal(t, 0, r.code, r.stderr) // Scenario: "Success".
	require.NotNil(t, r.add)
	assert.Empty(t, r.add.StartDir)
	assert.Equal(t, []string{"go", "ghcr.io/acme/doup-foo:1.0.0"}, r.add.Plugins)
	assert.False(t, r.add.DryRun)
	assert.NotNil(t, r.add.Logger)
	assert.Nil(t, r.add.Registry, "core builds the client with the docker config's credentials")
}

// Scenario: "Given directory".
func TestAddAddsFromTheGivenDirectory(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "add", "go", "--dir", "../app/src")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "../app/src", r.add.StartDir)
}

// Scenario: "Dry run".
func TestAddDryRun(t *testing.T) {
	r := runDoup(t, nil, fakes{add: func(_ context.Context, opts doupcore.AddOptions) (*doupcore.AddReport, error) {
		return addedGo(opts.DryRun), nil
	}}, "add", "go", "npm", "--dry-run")
	require.Equal(t, 0, r.code, r.stderr)
	assert.True(t, r.add.DryRun)
	assert.Equal(t, ""+
		"  would add  go   go@^0.1.7\n"+
		"  present    npm  npm@^2.0\n"+
		"  added      go  "+goImage+":0.1.7@"+digestB+"\n"+
		"dry run: nothing written\n",
		r.stdout)
}

// Scenario: "No plugins".
func TestAddNeedsAPlugin(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "add")
	assert.Equal(t, 1, r.code)
	assert.Nil(t, r.add, "nothing is resolved or written")
	assert.Contains(t, r.stderr, "requires at least 1 arg")
	assert.Empty(t, r.stdout)

	r = runDoup(t, nil, fakes{}, "add", "go", "--nope")
	assert.Equal(t, 1, r.code)
	assert.Nil(t, r.add)
}

// Scenarios: "Added & present" & "Both written".
func TestAddReportShowsEachPluginTheLockChangesAndBothFiles(t *testing.T) {
	assert.Equal(t, ""+
		"  added      go   go@^0.1.7\n"+
		"  present    npm  npm@^2.0\n"+
		"  added      go  "+goImage+":0.1.7@"+digestB+"\n"+
		"wrote /repo/doup.yaml & /repo/doup.lock\n",
		renderAdd(colorprofile.NoTTY, addedGo(false)))
}

// addedPinned is a report of adding a plugin pinned to a digest, which isn't locked, with the given lock.
func addedPinned(lock *doupcore.LockReport) *doupcore.AddReport {
	return &doupcore.AddReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins: []doupcore.AddedPlugin{{
			Requested: "ghcr.io/acme/doup-foo@" + digestA, Name: "acme-doup-foo",
			Use: "ghcr.io/acme/doup-foo@" + digestA, Status: doupcore.AddAdded,
		}},
		Written: true,
		Lock:    lock,
	}
}

// Scenario: "Lock up to date".
func TestAddReportSaysWhenOnlyTheConfigWasWritten(t *testing.T) {
	report := addedPinned(&doupcore.LockReport{
		Path:    "/repo/doup.lock",
		Plugins: []doupcore.LockedPlugin{{Name: "go", Image: goImage, Tag: "0.1.7", Digest: digestB}},
	})
	assert.Equal(t, ""+
		"  added      acme-doup-foo  ghcr.io/acme/doup-foo@"+digestA+"\n"+
		"wrote /repo/doup.yaml, /repo/doup.lock is up to date\n",
		renderAdd(colorprofile.NoTTY, report))
}

// Scenario: "Nothing to lock".
func TestAddReportSaysWhenThereIsNothingToLock(t *testing.T) {
	report := addedPinned(&doupcore.LockReport{Path: "/repo/doup.lock"})
	assert.Equal(t, ""+
		"  added      acme-doup-foo  ghcr.io/acme/doup-foo@"+digestA+"\n"+
		"wrote /repo/doup.yaml, no plugins to lock\n",
		renderAdd(colorprofile.NoTTY, report))
}

// Scenario: "Everything present".
func TestAddReportSaysWhenTheConfigIsUnchanged(t *testing.T) {
	report := &doupcore.AddReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins:    []doupcore.AddedPlugin{{Requested: "go", Name: "go", Use: "go@^0.1", Status: doupcore.AddPresent}},
	}
	assert.Equal(t, ""+
		"  present    go  go@^0.1\n"+
		"/repo/doup.yaml is unchanged\n",
		renderAdd(colorprofile.NoTTY, report))
}

// Scenario: "No version tags".
func TestAddReportNotesAnImageWithoutVersionTags(t *testing.T) {
	report := &doupcore.AddReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins: []doupcore.AddedPlugin{{
			Requested: "ghcr.io/acme/doup-foo", Name: "acme-doup-foo", Use: "ghcr.io/acme/doup-foo",
			Status: doupcore.AddAdded, NoVersionTags: true,
		}},
		Written: true,
		Lock: &doupcore.LockReport{
			Path: "/repo/doup.lock",
			Plugins: []doupcore.LockedPlugin{{
				Name: "acme-doup-foo", Image: "ghcr.io/acme/doup-foo", Tag: "latest", Digest: digestA,
				Status: doupcore.LockAdded,
			}},
			Written: true,
		},
	}
	assert.Equal(t, ""+
		"  added      acme-doup-foo  ghcr.io/acme/doup-foo  (no version tags, using latest)\n"+
		"  added      acme-doup-foo  ghcr.io/acme/doup-foo:latest@"+digestA+"\n"+
		"wrote /repo/doup.yaml & /repo/doup.lock\n",
		renderAdd(colorprofile.NoTTY, report))
}

func TestAddReportColoursOnlyAddEmphasis(t *testing.T) {
	for _, dryRun := range []bool{false, true} {
		styled := renderAdd(colorprofile.ANSI, addedGo(dryRun))
		assert.NotEqual(t, renderAdd(colorprofile.NoTTY, addedGo(dryRun)), styled)
		assert.Equal(t, renderAdd(colorprofile.NoTTY, addedGo(dryRun)), ansiCodes.ReplaceAllString(styled, ""))
	}
}

// Scenario: "Quiet".
func TestAddReportIsWrittenWhenQuiet(t *testing.T) {
	r := runDoup(t, nil, fakes{add: func(_ context.Context, opts doupcore.AddOptions) (*doupcore.AddReport, error) {
		opts.Logger.Error("this is never shown")
		return addedGo(false), nil
	}}, "add", "go", "npm", "-qq")
	require.Equal(t, 0, r.code)
	assert.Empty(t, r.stderr)
	assert.Equal(t, renderAdd(colorprofile.NoTTY, addedGo(false)), r.stdout)
}

// Scenarios: "No config", "Script plugin", "Image that doesn't exist" & "Failure".
func TestAddFailuresShowTheirChainWithoutAReport(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"no config": {
			err:  &doupcore.NoConfigError{StartDir: "."},
			want: "no doup.json, doup.yaml or doup.yml was found in . or any parent up to the repo's root",
		},
		"script plugin": {
			err: &doupcore.UnsupportedPluginError{
				Plugin: "./apm.ts", Reason: "script plugins are not supported yet, add it to the config by hand",
			},
			want: `cannot add plugin "./apm.ts": script plugins are not supported yet, add it to the config by hand`,
		},
		"registry failure": {
			err: &doupcore.PluginLockError{Plugin: "acme", Err: fmt.Errorf("list tags: %w",
				errors.New("unauthorized: the image may not exist or may not be public"))},
			want: `failed to lock plugin "acme": list tags: unauthorized: the image may not exist or may not be public`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := runDoup(t, nil, fakes{add: func(context.Context, doupcore.AddOptions) (*doupcore.AddReport, error) {
				return nil, tc.err
			}}, "add", "go")
			assert.Equal(t, 1, r.code)
			assert.Contains(t, r.stderr, tc.want)
			assert.Empty(t, r.stdout)
		})
	}
}

// Scenario: "Ctrl+C while resolving".
func TestAddCancelledExitsNonZero(t *testing.T) {
	r := runDoup(t, nil, fakes{add: func(context.Context, doupcore.AddOptions) (*doupcore.AddReport, error) {
		return nil, context.Canceled
	}}, "add", "go")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "context canceled")
	assert.Empty(t, r.stdout)
}
