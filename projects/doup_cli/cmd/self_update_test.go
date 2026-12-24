package main

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupselfupdate "github.com/brad-jones/doup-openspec/projects/doup_selfupdate"
)

const (
	testExe        = "/home/me/.local/bin/doup"
	testReleaseURL = "https://github.com/brad-jones/doup-openspec/releases/tag/v0.2.0"
	testToken      = "ghp_s3cr3tt0k3n"
)

// fakeUpdater stands in for doup_selfupdate, recording what it was asked to do.
type fakeUpdater struct {
	opts    doupselfupdate.Options
	release *doupselfupdate.Release
	managed string

	latestErr, downloadErr, verifyErr, writableErr, installErr error

	calls     []string
	installed []string // exe & version
}

func (f *fakeUpdater) Latest(context.Context) (*doupselfupdate.Release, error) {
	f.calls = append(f.calls, "latest")
	return f.release, f.latestErr
}

func (f *fakeUpdater) Download(context.Context, *doupselfupdate.Asset, func(int64)) ([]byte, error) {
	f.calls = append(f.calls, "download")
	return []byte("archive"), f.downloadErr
}

func (f *fakeUpdater) Verify(context.Context, []byte) error {
	f.calls = append(f.calls, "verify")
	return f.verifyErr
}

func (f *fakeUpdater) Unpack(*doupselfupdate.Asset, []byte) ([]byte, error) {
	f.calls = append(f.calls, "unpack")
	return []byte("executable"), nil
}

func (f *fakeUpdater) CheckWritable(exe string) error {
	f.calls = append(f.calls, "checkWritable "+exe)
	return f.writableErr
}

func (f *fakeUpdater) Install(_ context.Context, exe string, _ []byte, version string) error {
	f.calls = append(f.calls, "install")
	f.installed = []string{exe, version}
	return f.installErr
}

func (f *fakeUpdater) CleanUp(exe string) { f.calls = append(f.calls, "cleanUp "+exe) }

func (f *fakeUpdater) ManagedBy(string) string { return f.managed }

func (f *fakeUpdater) called(name string) bool {
	return slices.ContainsFunc(f.calls, func(call string) bool { return strings.HasPrefix(call, name) })
}

// fakePlan is a planned upgrade, whose Apply writes what its report says it changes.
type fakePlan struct {
	report   *doupcore.UpgradeReport
	applyErr error
	applies  int
}

func (p *fakePlan) Report() *doupcore.UpgradeReport { return p.report }

func (p *fakePlan) Apply() (*doupcore.UpgradeReport, error) {
	p.applies++
	if p.applyErr != nil {
		return nil, p.applyErr
	}
	p.report.ConfigWritten, p.report.LockWritten = p.report.ConfigChanged, p.report.LockChanged
	return p.report, nil
}

// selfUpdateSetup is the world doup self-update runs in. Zero values are: doup 0.1.2 at testExe, a latest release
// 0.2.0 with an archive, a terminal-less stdin, & a repo whose one plugin is up to date.
type selfUpdateSetup struct {
	version  string
	env      map[string]string
	terminal bool
	stdin    io.Reader
	exe      string
	updater  *fakeUpdater
	plan     *fakePlan
	planErr  error
	probeErr error
	// handOverErr is what handing over returns, nil being a successful Windows child.
	handOverErr error
	ctx         context.Context
}

type selfUpdateRun struct {
	run
	updater *fakeUpdater
	plan    *fakePlan
	// planned is the options upgrading was planned with, nil when it wasn't.
	planned *doupcore.UpgradeOptions
	// probed & handedOver are the arguments the new doup was probed & handed over with, nil when it wasn't.
	probed, handedOver []string
	exe                string
}

func testRelease() *doupselfupdate.Release {
	return &doupselfupdate.Release{
		Version: semver.MustParse("0.2.0"),
		URL:     testReleaseURL,
		Asset:   &doupselfupdate.Asset{Name: "doup-linux-amd64.tar.gz", URL: "https://x/a", Size: 17_800_000},
	}
}

func upToDatePlan() *fakePlan {
	return &fakePlan{report: &doupcore.UpgradeReport{
		ConfigPath: "/repo/doup.yaml", LockPath: "/repo/doup.lock",
		Plugins: []doupcore.UpgradedPlugin{{
			Name: "go", Image: goImage, FromUse: "go@^0.1", Use: "go@^0.1", FromTag: "0.1.3", Tag: "0.1.3",
			Digest: digestA, Status: doupcore.LockKept,
		}},
	}}
}

func upgradingPlan() *fakePlan {
	return &fakePlan{report: &doupcore.UpgradeReport{
		ConfigPath: "/repo/doup.yaml", LockPath: "/repo/doup.lock", LockChanged: true,
		Plugins: []doupcore.UpgradedPlugin{{
			Name: "go", Image: goImage, FromUse: "go@^0.1", Use: "go@^0.1", FromTag: "0.1.3", Tag: "0.1.4",
			Digest: digestB, Status: doupcore.LockUpgraded,
		}},
	}}
}

func setVersion(t *testing.T, v string) {
	t.Helper()
	original := version
	version = v
	t.Cleanup(func() { version = original })
}

func runSelfUpdate(t *testing.T, s selfUpdateSetup, args ...string) selfUpdateRun {
	t.Helper()
	setVersion(t, cmpOr(s.version, "0.1.2"))
	r := selfUpdateRun{updater: s.updater, plan: s.plan, exe: cmpOr(s.exe, testExe)}
	if r.updater == nil {
		r.updater = &fakeUpdater{release: testRelease()}
	}
	if r.plan == nil {
		r.plan = upToDatePlan()
	}
	r.run = runDoup(t, s.env, fakes{ctx: s.ctx, configure: func(a *app) {
		a.terminal = func() bool { return s.terminal }
		if s.stdin != nil {
			a.stdin = s.stdin
		}
		a.executable = func() (string, error) { return r.exe, nil }
		a.newSelfUpdater = func(opts doupselfupdate.Options) selfUpdater {
			r.updater.opts = opts
			return r.updater
		}
		a.probe = func(_ context.Context, exe string, args []string) error {
			assert.Equal(t, r.exe, exe)
			r.probed = args
			return s.probeErr
		}
		a.handOver = func(exe string, args []string) error {
			assert.Equal(t, r.exe, exe)
			r.handedOver = args
			return s.handOverErr
		}
		a.planUpgrade = func(_ context.Context, opts doupcore.UpgradeOptions) (upgradePlan, error) {
			r.planned = &opts
			if s.planErr != nil {
				return nil, s.planErr
			}
			return r.plan, nil
		}
	}}, args...)
	return r
}

func cmpOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// Scenarios: "Both updated" & "Handed over".
func TestSelfUpdateUpdatesDoupThenHandsOver(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{}, "self-update", "--yes", "--dir", "app")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, []string{testExe, "0.2.0"}, r.updater.installed)
	assert.Equal(t, []string{"self-update", "--yes", "--dir", "app", "--continue"}, r.probed)
	assert.Equal(t, []string{"self-update", "--yes", "--dir", "app", "--continue"}, r.handedOver)
	assert.Nil(t, r.planned, "the new doup upgrades the plugins")
	assert.Equal(t, "  updated     doup 0.1.2 → 0.2.0 at "+testExe+"\n", r.stdout) // Scenario: "Updated".

	// The new doup, handed over to, upgrades the plugins.
	r = runSelfUpdate(t, selfUpdateSetup{version: "0.2.0", plan: upgradingPlan()},
		"self-update", "--yes", "--dir", "app", "--continue")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "app", r.planned.StartDir)
	assert.Equal(t, 1, r.plan.applies)
	assert.Contains(t, r.stdout, "upgraded")
	assert.Contains(t, r.stdout, goImage+":0.1.4@"+digestB+" (from 0.1.3)")
	assert.Contains(t, r.stdout, "wrote /repo/doup.lock")
}

// Scenario: "Handed over", with global flags too.
func TestSelfUpdateHandsOverTheExactArguments(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{}, "-v", "self-update", "-y", "--latest")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, []string{"-v", "self-update", "-y", "--latest", "--continue"}, r.handedOver)
}

// Scenario: "Continue".
func TestSelfUpdateContinueOnlyUpgradesThePlugins(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{}, "self-update", "--continue", "--yes")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Empty(t, r.updater.calls, "no release is looked for, & nothing is cleaned up")
	require.NotNil(t, r.planned)
	assert.Equal(t, 1, r.plan.applies)
}

// Scenarios: "Already up to date" & "Same release".
func TestSelfUpdateAlreadyUpToDate(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{version: "0.2.0"}, "self-update", "--yes")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, []string{"cleanUp " + testExe, "latest"}, r.updater.calls, "nothing is downloaded")
	assert.Nil(t, r.probed)
	require.NotNil(t, r.planned, "the plugins are still upgraded")
	assert.Equal(t, ""+
		"  up to date  doup 0.2.0 is up to date\n"+
		"  kept        go  "+goImage+":0.1.3@"+digestA+"\n"+
		"/repo/doup.yaml is up to date\n"+
		"/repo/doup.lock is up to date\n", r.stdout)
}

// Scenario: "Given directory".
func TestSelfUpdateUpgradesFromTheGivenDirectory(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{version: "0.2.0"}, "self-update", "--yes", "--dir", "../app/src")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "../app/src", r.planned.StartDir)
	assert.False(t, r.planned.Latest)
	assert.NotNil(t, r.planned.Logger)
}

// Scenario: "Positional argument".
func TestSelfUpdateTakesNoArguments(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{}, "self-update", "--yes", "go")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, `unknown command "go"`)
	assert.Empty(t, r.updater.calls)
	assert.Nil(t, r.planned)
	assert.Empty(t, r.stdout)
}

// Scenario: "Outside a repo".
func TestSelfUpdateOutsideARepo(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{planErr: &doupcore.NoConfigError{StartDir: "/home/me"}},
		"self-update", "--yes", "--continue")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "no repo config at or above /home/me, so no plugins to upgrade\n", r.stdout)
}

// Scenario: "Unreadable config".
func TestSelfUpdateFailsForAnUnreadableConfig(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{version: "0.2.0", planErr: errors.New(
		`invalid config file "/repo/doup.yaml": yaml: line 1: did not find expected node content`)},
		"self-update", "--yes")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "/repo/doup.yaml")
	assert.Equal(t, 0, r.plan.applies)
}

// Scenarios: "Past the range" & "Range raised".
func TestSelfUpdateLatestRaisesRanges(t *testing.T) {
	plan := &fakePlan{report: &doupcore.UpgradeReport{
		ConfigPath: "/repo/doup.yaml", LockPath: "/repo/doup.lock", ConfigChanged: true, LockChanged: true,
		Plugins: []doupcore.UpgradedPlugin{{
			Name: "go", Image: goImage, FromUse: "go@^0.1", Use: "go@^0.2.0", FromTag: "0.1.3", Tag: "0.2.0",
			Digest: digestB, Status: doupcore.LockUpgraded,
		}},
		Removed: []doupcore.LockRemoved{{Image: goImage, Requirement: "^0.1"}},
	}}
	r := runSelfUpdate(t, selfUpdateSetup{plan: plan}, "self-update", "--yes", "--latest", "--continue")
	require.Equal(t, 0, r.code, r.stderr)
	assert.True(t, r.planned.Latest)
	assert.Equal(t, ""+
		"  upgraded    go  "+goImage+":0.2.0@"+digestB+" (from 0.1.3)\n"+
		"                  use go@^0.1 → go@^0.2.0\n"+
		"  removed         "+goImage+"@^0.1\n"+
		"wrote /repo/doup.yaml\n"+
		"wrote /repo/doup.lock\n", r.stdout)
}

// Scenario: "Newer release outside the range".
func TestSelfUpdateReportsANewerReleaseOutsideTheRange(t *testing.T) {
	plan := upToDatePlan()
	plan.report.Plugins[0].NewerRelease = "0.2.0"
	r := runSelfUpdate(t, selfUpdateSetup{plan: plan}, "self-update", "--yes", "--continue")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, ""+
		"  kept        go  "+goImage+":0.1.3@"+digestA+"\n"+
		"                  0.2.0 is outside ^0.1, --latest upgrades to it\n"+
		"/repo/doup.yaml is up to date\n"+
		"/repo/doup.lock is up to date\n", r.stdout)
}

// Scenarios: "Asked to update doup" & "Keep doup".
func TestSelfUpdateAsksBeforeUpdatingDoup(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{terminal: true, stdin: strings.NewReader("n\n")}, "self-update")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, "Update doup 0.1.2 to 0.2.0 at "+testExe+"? [Y/n]")
	assert.False(t, r.updater.called("download"), "nothing is downloaded")
	assert.False(t, r.updater.called("install"))
	assert.Contains(t, r.stdout, "  kept        doup 0.1.2, kept as it is (0.2.0 is out)\n")
	require.NotNil(t, r.planned, "the plugins are still upgraded")
}

// Scenario: "Default".
func TestSelfUpdateDefaultsToUpdating(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{terminal: true, stdin: strings.NewReader("\n")}, "self-update")
	require.Equal(t, 0, r.code, r.stderr)
	assert.True(t, r.updater.called("install"))
	assert.Equal(t, []string{"self-update", "--continue"}, r.handedOver)
}

// Scenarios: "Package managed default" & "Homebrew".
func TestSelfUpdateOfAPackageManagedDoup(t *testing.T) {
	setup := selfUpdateSetup{
		terminal: true, stdin: strings.NewReader("\n"), exe: "/opt/homebrew/bin/doup",
		updater: &fakeUpdater{release: testRelease(), managed: "Homebrew"},
	}
	r := runSelfUpdate(t, setup, "self-update")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, "/opt/homebrew/bin/doup looks installed by Homebrew, which won't know doup was updated")
	assert.Contains(t, r.stderr, "Update doup 0.1.2 to 0.2.0 at /opt/homebrew/bin/doup? [y/N]")
	assert.False(t, r.updater.called("install"), "doup is kept as it is")
	assert.Contains(t, r.stdout, "kept as it is")

	// The warning explains the question's default, so -q doesn't hide it.
	setup.updater = &fakeUpdater{release: testRelease(), managed: "Homebrew"}
	setup.stdin = strings.NewReader("\n")
	r = runSelfUpdate(t, setup, "self-update", "-q")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, "looks installed by Homebrew")

	// With --yes, it warns & updates.
	setup.updater = &fakeUpdater{release: testRelease(), managed: "Homebrew"}
	r = runSelfUpdate(t, setup, "self-update", "--yes")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, "looks installed by Homebrew")
	assert.True(t, r.updater.called("install"))
}

// Scenarios: "Asked to write the files" & "Ctrl+C at a question".
func TestSelfUpdateAsksBeforeWritingTheFiles(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{
		version: "0.2.0", terminal: true, stdin: strings.NewReader("y\n"), plan: upgradingPlan(),
	}, "self-update")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, ""+
		"  upgraded    go  "+goImage+":0.1.4@"+digestB+" (from 0.1.3)\n"+
		"would write /repo/doup.lock\n"+
		"Write /repo/doup.lock? [Y/n] ")
	assert.Equal(t, 1, r.plan.applies, "the plan shown is the one applied")
	assert.Contains(t, r.stdout, "wrote /repo/doup.lock\n")
}

// Scenario: "Keep the files".
func TestSelfUpdateKeepsTheFiles(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{
		version: "0.2.0", terminal: true, stdin: strings.NewReader("n\n"), plan: upgradingPlan(),
	}, "self-update")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, 0, r.plan.applies)
	assert.Equal(t, ""+
		"  up to date  doup 0.2.0 is up to date\n"+
		"left the plugins as they were\n", r.stdout)
}

// Scenario: "Nothing to write".
func TestSelfUpdateDoesntAskWhenThereIsNothingToWrite(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{version: "0.2.0", terminal: true, stdin: strings.NewReader("")},
		"self-update")
	require.Equal(t, 0, r.code, r.stderr)
	assert.NotContains(t, r.stderr, "?")
	assert.Contains(t, r.stdout, "kept        go")
}

// Scenario: "Ctrl+C at a question".
func TestSelfUpdateInterruptedAtAQuestion(t *testing.T) {
	stdin, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(100*time.Millisecond, cancel)

	r := runSelfUpdate(t, selfUpdateSetup{
		version: "0.2.0", terminal: true, stdin: stdin, plan: upgradingPlan(), ctx: ctx,
	}, "self-update")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "Write /repo/doup.lock?")
	assert.Contains(t, r.stderr, "context canceled")
	assert.Equal(t, 0, r.plan.applies, "doup.lock is unchanged")
}

// Scenario: "In CI".
func TestSelfUpdateNeedsATerminalOrYes(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{}, "self-update")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "needs stdin & stderr to be a terminal")
	assert.Contains(t, r.stderr, "--yes")
	assert.Empty(t, r.updater.calls, "no request is made")
	assert.Nil(t, r.planned)
	assert.Empty(t, r.stdout)
}

// Scenarios: "New release without the hand over" & "New doup can't be run".
func TestSelfUpdateChecksTheHandOver(t *testing.T) {
	for name, err := range map[string]error{
		"without the hand over": errors.New("exit status 1"),
		"can't be run":          errors.New("fork/exec " + testExe + ": exec format error"),
	} {
		t.Run(name, func(t *testing.T) {
			r := runSelfUpdate(t, selfUpdateSetup{probeErr: err}, "self-update", "--yes")
			assert.Equal(t, 1, r.code)
			assert.True(t, r.updater.called("install"))
			assert.Nil(t, r.handedOver, "it doesn't hand over")
			assert.Nil(t, r.planned)
			assert.Contains(t, r.stderr, "doup was updated to 0.2.0, but the plugins weren't upgraded")
			assert.Contains(t, r.stderr, err.Error())
			assert.Contains(t, r.stderr, "run `doup self-update` again")
		})
	}
}

// The new doup failing to start once handed over is a failed hand over too, & its exit status is the run's.
func TestSelfUpdateHandOverFailures(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{handOverErr: errors.New("exec format error")}, "self-update", "--yes")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "the plugins weren't upgraded")

	r = runSelfUpdate(t, selfUpdateSetup{handOverErr: &exitError{code: 3}}, "self-update", "--yes")
	assert.Equal(t, 3, r.code)
	assert.NotContains(t, r.stderr, "exit status 3", "the new doup already showed its error")
}

// Scenario: "Quiet".
func TestSelfUpdateQuietStillAsks(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{terminal: true, stdin: strings.NewReader("n\n")}, "self-update", "-q")
	require.Equal(t, 0, r.code, r.stderr)
	assert.NotContains(t, r.stderr, "doup: ")
	assert.Contains(t, r.stderr, "Update doup 0.1.2 to 0.2.0")

	r = runSelfUpdate(t, selfUpdateSetup{}, "self-update", "--yes")
	assert.Contains(t, r.stderr, "doup: checking for a newer doup than 0.1.2\n")
	assert.Contains(t, r.stderr, "doup: downloading doup-linux-amd64.tar.gz (17.8 MB)\n")
	assert.Contains(t, r.stderr, "doup: verifying the build provenance of doup-linux-amd64.tar.gz\n")
}

// Scenario: "Verification fails".
func TestSelfUpdateVerificationFails(t *testing.T) {
	updater := &fakeUpdater{release: testRelease(), verifyErr: &doupselfupdate.ProvenanceError{
		Digest: "sha256:abc", Err: errors.New("GitHub has no attestation of it"),
	}}
	r := runSelfUpdate(t, selfUpdateSetup{updater: updater}, "self-update", "--yes")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "couldn't be verified")
	assert.False(t, updater.called("unpack"))
	assert.False(t, updater.called("install"), "doup is unchanged")
	assert.Nil(t, r.planned, "the plugins aren't upgraded")
}

// Scenarios: "Local build" & "Version that isn't semver".
func TestSelfUpdateNeverReplacesADevelopmentBuild(t *testing.T) {
	for _, v := range []string{"0.0.0-dev", "foo"} {
		t.Run(v, func(t *testing.T) {
			r := runSelfUpdate(t, selfUpdateSetup{version: v}, "self-update", "--yes")
			require.Equal(t, 0, r.code, r.stderr)
			assert.Contains(t, r.stdout, "doup "+v+" is a development build, so isn't updated (the latest release is 0.2.0)")
			assert.Equal(t, []string{"cleanUp " + testExe, "latest"}, r.updater.calls, "nothing is downloaded")
			require.NotNil(t, r.planned)
		})
	}
}

func TestSelfUpdateWithoutAnArchiveForThePlatform(t *testing.T) {
	release := testRelease()
	release.Asset = nil
	r := runSelfUpdate(t, selfUpdateSetup{updater: &fakeUpdater{release: release}}, "self-update", "--yes")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stdout, "no archive")
	assert.Contains(t, r.stdout, testReleaseURL)
	assert.False(t, r.updater.called("download"))
	require.NotNil(t, r.planned)
}

// Scenario: "Installed by root".
func TestSelfUpdateInstalledByRoot(t *testing.T) {
	updater := &fakeUpdater{release: testRelease(), writableErr: &doupselfupdate.NotWritableError{
		Executable: "/usr/local/bin/doup", Err: errors.New("permission denied"),
	}}
	r := runSelfUpdate(t, selfUpdateSetup{updater: updater, exe: "/usr/local/bin/doup"}, "self-update", "--yes")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "/usr/local/bin/doup")
	assert.Contains(t, r.stderr, testReleaseURL)
	assert.False(t, updater.called("download"), "nothing is downloaded")
}

// Scenario: "Interrupted while downloading".
func TestSelfUpdateInterruptedWhileDownloading(t *testing.T) {
	updater := &fakeUpdater{release: testRelease(), downloadErr: context.Canceled}
	r := runSelfUpdate(t, selfUpdateSetup{updater: updater}, "self-update", "--yes")
	assert.Equal(t, 1, r.code)
	assert.False(t, updater.called("install"))
	assert.Nil(t, r.planned)
}

// Scenario: "Windows leftover".
func TestSelfUpdateCleansUpBesideTheExecutable(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{version: "0.2.0"}, "self-update", "--yes")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "cleanUp "+testExe, r.updater.calls[0])

	r = runSelfUpdate(t, selfUpdateSetup{}, "self-update", "--yes", "--continue")
	assert.False(t, r.updater.called("cleanUp"), "not under --continue")
}

// The token is sent to GitHub, & never shown.
func TestSelfUpdateTokens(t *testing.T) {
	updater := &fakeUpdater{latestErr: errors.New("GitHub refused Bearer " + testToken)}
	r := runSelfUpdate(t, selfUpdateSetup{
		env:     map[string]string{"GITHUB_TOKEN": testToken, "GH_TOKEN": "other"},
		updater: updater,
	}, "self-update", "--yes")
	assert.Equal(t, 1, r.code)
	assert.Equal(t, testToken, updater.opts.Token)
	assert.Equal(t, "doup/0.1.2", updater.opts.UserAgent)
	assert.NotContains(t, r.stderr+r.stdout, testToken)
	assert.Contains(t, r.stderr, "<redacted>")

	updater = &fakeUpdater{release: testRelease()}
	r = runSelfUpdate(t, selfUpdateSetup{env: map[string]string{"GH_TOKEN": testToken}, updater: updater},
		"self-update", "--yes")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, testToken, updater.opts.Token)

	updater = &fakeUpdater{release: testRelease()}
	r = runSelfUpdate(t, selfUpdateSetup{updater: updater}, "self-update", "--yes")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Empty(t, updater.opts.Token)
}

func TestSelfUpdateHidesContinue(t *testing.T) {
	r := runSelfUpdate(t, selfUpdateSetup{}, "self-update", "--help")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stdout, "--latest")
	assert.NotContains(t, r.stdout, "--continue")
}
