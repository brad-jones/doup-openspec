// Package doupcore is the programmatic interface of doup as a whole: it updates the dependencies of every repo the bot
// is configured for, opening, updating & closing pull requests, & locks a repo config's plugins. doup's CLI is a thin
// layer over it. See README.md.
package doupcore

import (
	"context"

	"github.com/brad-jones/doup-openspec/projects/doup_core/src"
)

// Update updates every repo of the bot config, up to `concurrency.repos` at once. It never fails as a whole: every
// error is confined to the repo, dependency or action it hit, & recorded in the report.
func Update(ctx context.Context, opts Options) *UpdateReport { return src.Update(ctx, opts) }

// UpdateLocal updates only the repo checked out at, or above, dir (the current dir when empty), with its config & lock
// file as they are in the checkout, in a fresh clone of its origin. It fails before anything runs when dir isn't in a
// working tree, the repo has no origin or its config can't be loaded.
func UpdateLocal(ctx context.Context, dir string, opts Options) (*UpdateReport, error) {
	return src.UpdateLocal(ctx, dir, opts)
}

// Lock pins every image plugin of the repo config to a tag & digest in the doup.lock beside it.
func Lock(ctx context.Context, opts LockOptions) (*LockReport, error) { return src.Lock(ctx, opts) }

// Add adds ecosystem plugins to the repo config, pinning those given without a version to a caret range on their
// highest release, then locks the edited config. Everything is resolved before either file is written.
func Add(ctx context.Context, opts AddOptions) (*AddReport, error) { return src.Add(ctx, opts) }

// PlanUpgrade works out upgrading every image plugin of the repo config: each is re-resolved as Lock's UpgradeAll does,
// newer releases outside their ranges are found, & with Latest those ranges are raised. Nothing is written until the
// plan is applied, which writes exactly what it reports.
func PlanUpgrade(ctx context.Context, opts UpgradeOptions) (*UpgradePlan, error) {
	return src.PlanUpgrade(ctx, opts)
}

// Remove removes ecosystem plugins from the repo config, matched by name, image or script path, then locks the edited
// config. Everything is checked & resolved before either file is written.
func Remove(ctx context.Context, opts RemoveOptions) (*RemoveReport, error) {
	return src.Remove(ctx, opts)
}

// NewFingerprint is the fingerprint of the current host revision, with a platform & an ecosystem plugin running the
// images pinned to the given digests, with their `with` as written in the config file.
func NewFingerprint(platformDigest string, platformWith map[string]any, ecosystemDigest string,
	ecosystemWith map[string]any,
) Fingerprint {
	return src.NewFingerprint(platformDigest, platformWith, ecosystemDigest, ecosystemWith)
}

// CommitMessage is an update's commit message & pull request title.
func CommitMessage(u *PlannedUpdate) string { return src.CommitMessage(u) }

// Running an update & its report.
type (
	// Options configure an update run. A zero value of every field is a sensible default.
	Options = src.Options
	// UpdateReport is what happened in a run, a RepoReport per repo.
	UpdateReport = src.UpdateReport
	// RepoReport is what happened to a repo.
	RepoReport = src.RepoReport
	// RepoID identifies a repo in reports & events.
	RepoID = src.RepoID
	// ActionResult is an action & how it turned out.
	ActionResult = src.ActionResult
	// Outcome is how an action turned out.
	Outcome = src.Outcome
	// OutcomeKind is the kind of an Outcome.
	OutcomeKind = src.OutcomeKind
	// Stage is a stage of a repo's update.
	Stage = src.Stage
)

// The kinds of outcome.
const (
	OutcomePlanned      = src.OutcomePlanned
	OutcomeSkipped      = src.OutcomeSkipped
	OutcomeDone         = src.OutcomeDone
	OutcomeFailed       = src.OutcomeFailed
	OutcomeNotAttempted = src.OutcomeNotAttempted
)

// The stages of a repo's update, in pipeline order.
const (
	StageClone     = src.StageClone
	StageConfig    = src.StageConfig
	StagePlugins   = src.StagePlugins
	StageDiscover  = src.StageDiscover
	StageLookup    = src.StageLookup
	StageObserve   = src.StageObserve
	StageReconcile = src.StageReconcile
	StageExecute   = src.StageExecute
)

// Actions, updates & their reasons.
type (
	// Action is something decided in a repo, & why.
	Action = src.Action
	// ActionKind is what an action does.
	ActionKind = src.ActionKind
	// PlannedUpdate is an update of a dependency to one version, on a branch & pull request of its own.
	PlannedUpdate = src.PlannedUpdate
	// UpdateKind says whether an update is to the next or the latest version.
	UpdateKind = src.UpdateKind
	// Reason is why an action was decided, written for a repo's maintainers.
	Reason = src.Reason
	// CreateReason is why an update gets a new pull request.
	CreateReason = src.CreateReason
	// ClosedPR is a pull request closed without being merged, at a version.
	ClosedPR = src.ClosedPR
	// UpdateReason is why an open pull request is rebuilt.
	UpdateReason = src.UpdateReason
	// UpdateKindReason is the kind of an UpdateReason.
	UpdateKindReason = src.UpdateKindReason
	// SkipReason is why an update is left as it is.
	SkipReason = src.SkipReason
	// SkipKind is the kind of a SkipReason.
	SkipKind = src.SkipKind
	// CloseReason is why a pull request is closed.
	CloseReason = src.CloseReason
	// CloseKind is the kind of a CloseReason.
	CloseKind = src.CloseKind
	// DeleteReason is why a branch is deleted.
	DeleteReason = src.DeleteReason
	// DeleteKind is the kind of a DeleteReason.
	DeleteKind = src.DeleteKind
	// Fingerprint records what built a pull request.
	Fingerprint = src.Fingerprint
	// DoupChange is something that changed in what builds a pull request.
	DoupChange = src.DoupChange
)

const (
	ActionCreatePr     = src.ActionCreatePr
	ActionUpdatePr     = src.ActionUpdatePr
	ActionClosePr      = src.ActionClosePr
	ActionDeleteBranch = src.ActionDeleteBranch
	ActionSkip         = src.ActionSkip

	Next   = src.Next
	Latest = src.Latest

	UpdateNewVersion  = src.UpdateNewVersion
	UpdateDoupChanged = src.UpdateDoupChanged
	UpdateBehind      = src.UpdateBehind

	SkipForeign  = src.SkipForeign
	SkipClosed   = src.SkipClosed
	SkipUpToDate = src.SkipUpToDate

	CloseNoLongerUsed = src.CloseNoLongerUsed
	CloseUpToDate     = src.CloseUpToDate
	CloseNotNeeded    = src.CloseNotNeeded

	DeleteClosing = src.DeleteClosing
	DeleteClosed  = src.DeleteClosed
	DeleteUnused  = src.DeleteUnused

	ChangeUnrecorded    = src.ChangeUnrecorded
	ChangeHost          = src.ChangeHost
	ChangePlatform      = src.ChangePlatform
	ChangePlatformWith  = src.ChangePlatformWith
	ChangeEcosystem     = src.ChangeEcosystem
	ChangeEcosystemWith = src.ChangeEcosystemWith

	// HostRevision is the revision of core's own part in building a pull request, recorded in its fingerprint.
	HostRevision = src.HostRevision
	// MaxBodyLen is the most a pull request body grows to, in bytes.
	MaxBodyLen = src.MaxBodyLen
)

// Errors, recognised with errors.As & errors.Is.
type (
	// RepoError is why a repo couldn't be updated.
	RepoError = src.RepoError
	// DependencyError is why a dependency's versions couldn't be looked up.
	DependencyError = src.DependencyError
	// ActionError is why an action failed.
	ActionError = src.ActionError
	// ActionOp is the step of an action that failed.
	ActionOp = src.ActionOp
)

const (
	OpWorktree     = src.OpWorktree
	OpApply        = src.OpApply
	OpCommit       = src.OpCommit
	OpPush         = src.OpPush
	OpCreatePr     = src.OpCreatePr
	OpUpdatePr     = src.OpUpdatePr
	OpClosePr      = src.OpClosePr
	OpDeleteBranch = src.OpDeleteBranch
)

var (
	// ErrNothingChanged fails an update whose plugin changed no file.
	ErrNothingChanged = src.ErrNothingChanged
	// ErrNoRepoConfig fails a repo that has no doup.json, doup.yaml or doup.yml.
	ErrNoRepoConfig = src.ErrNoRepoConfig
)

// Progress events, see ADR-0030.
type (
	// Event is the progress of a run, one of the types below.
	Event            = src.Event
	RunStarted       = src.RunStarted
	RepoStarted      = src.RepoStarted
	StageEntered     = src.StageEntered
	UpdateAvailable  = src.UpdateAvailable
	BranchInspecting = src.BranchInspecting
	BranchInspected  = src.BranchInspected
	ActionPlanned    = src.ActionPlanned
	ActionFinished   = src.ActionFinished
	RepoFinished     = src.RepoFinished
	RunFinished      = src.RunFinished
)

// Plugins, as the pipeline uses them. Options.Plugins swaps the default, doup_host backed loader for another.
type (
	PluginLoader       = src.PluginLoader
	Platform           = src.Platform
	Ecosystem          = src.Ecosystem
	PlatformContainer  = src.PlatformContainer
	EcosystemContainer = src.EcosystemContainer
)

// Locking.
type (
	// LockOptions configure locking.
	LockOptions = src.LockOptions
	// LockReport is what locking did.
	LockReport = src.LockReport
	// LockedPlugin is a plugin as locked.
	LockedPlugin = src.LockedPlugin
	// LockStatus is what locking did to a plugin.
	LockStatus = src.LockStatus

	NoConfigError      = src.NoConfigError
	UnknownPluginError = src.UnknownPluginError
	NoMatchingTagError = src.NoMatchingTagError
	PluginLockError    = src.PluginLockError
)

const (
	LockKept     = src.LockKept
	LockAdded    = src.LockAdded
	LockUpgraded = src.LockUpgraded
)

// Adding.
type (
	// AddOptions configure adding.
	AddOptions = src.AddOptions
	// AddReport is what adding did.
	AddReport = src.AddReport
	// AddedPlugin is a plugin adding was asked for, & what came of it.
	AddedPlugin = src.AddedPlugin
	// AddStatus is what adding did with a plugin.
	AddStatus = src.AddStatus

	UnsupportedPluginError = src.UnsupportedPluginError
	ConfigWrittenError     = src.ConfigWrittenError
)

const (
	AddAdded   = src.AddAdded
	AddPresent = src.AddPresent
)

// ErrNoPluginsToAdd is returned by Add when it is given no plugins.
var ErrNoPluginsToAdd = src.ErrNoPluginsToAdd

// Upgrading.
type (
	// UpgradeOptions configure upgrading.
	UpgradeOptions = src.UpgradeOptions
	// UpgradePlan is an upgrade worked out but not yet written.
	UpgradePlan = src.UpgradePlan
	// UpgradeReport is what upgrading does, or did once applied.
	UpgradeReport = src.UpgradeReport
	// UpgradedPlugin is a plugin as upgraded.
	UpgradedPlugin = src.UpgradedPlugin
)

// Removing.
type (
	// RemoveOptions configure removing.
	RemoveOptions = src.RemoveOptions
	// RemoveReport is what removing did.
	RemoveReport = src.RemoveReport
	// RemovedPlugin is a plugin removing was asked for, & what came of it.
	RemovedPlugin = src.RemovedPlugin
	// RemoveStatus is what removing did with a plugin.
	RemoveStatus = src.RemoveStatus

	UnremovablePluginError = src.UnremovablePluginError
	LastEcosystemError     = src.LastEcosystemError
)

const (
	RemoveRemoved    = src.RemoveRemoved
	RemoveNotPresent = src.RemoveNotPresent
)

// ErrNoPluginsToRemove is returned by Remove when it is given no plugins.
var ErrNoPluginsToRemove = src.ErrNoPluginsToRemove

// CacheDir is doup's cache dir: getenv("DOUP_CACHE_DIR") made absolute when not empty, else DefaultCacheDir().
func CacheDir(getenv func(string) string) (string, error) { return src.CacheDir(getenv) }

// DefaultCacheDir is <os.UserCacheDir()>/doup, or an error wrapping ErrNoCacheDir.
func DefaultCacheDir() (string, error) { return src.DefaultCacheDir() }

// CacheNames are the names of doup's caches, in doup's order.
func CacheNames() []string { return src.CacheNames() }

// ReadCaches reads every cache, in doup's order. A cache whose dir doesn't exist holds nothing. It changes nothing &
// needs no container runtime.
func ReadCaches(ctx context.Context, opts CacheOptions) ([]CacheStatus, error) {
	return src.ReadCaches(ctx, opts)
}

// ClearCaches clears the caches named in opts.Caches, or every cache, in doup's order, returning the names cleared.
// An unknown name fails it before anything is cleared. It needs no container runtime.
func ClearCaches(ctx context.Context, opts CacheOptions) ([]string, error) {
	return src.ClearCaches(ctx, opts)
}

// Caches.
type (
	// CacheOptions configure reading & clearing doup's caches.
	CacheOptions = src.CacheOptions
	// CacheStatus is one cache: its name, its dir, how many responses it holds & their total size in bytes.
	CacheStatus = src.CacheStatus

	UnknownCacheError = src.UnknownCacheError
	CacheError        = src.CacheError
)

// ErrNoCacheDir is returned when DOUP_CACHE_DIR isn't set & the OS has no per-user cache dir.
var ErrNoCacheDir = src.ErrNoCacheDir
