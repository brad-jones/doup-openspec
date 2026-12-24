// Package doupcore is the programmatic interface of doup as a whole: it updates the dependencies of every repo the bot
// is configured for, opening, updating & closing pull requests, & locks a repo config's plugins. doup's CLI is a thin
// layer over it. See README.md.
package doupcore

import (
	"context"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"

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

// Rebase brings the one doup pull request at prURL up to date with its default branch, as Update would, without
// touching any other pull request or branch. Its repo is the bot config's repo whose origin's host & path the URL is
// under. It fails before anything runs when prURL isn't an http or https URL or no repo of the bot config has it.
func Rebase(ctx context.Context, prURL string, opts Options) (*UpdateReport, error) {
	return src.Rebase(ctx, prURL, opts)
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

// CommitMessage is an update's commit message: its title, & a line per update for a grouped update.
func CommitMessage(u *PlannedUpdate) string { return src.CommitMessage(u) }

// Title is an update's pull request title, always one line.
func Title(u *PlannedUpdate) string { return src.Title(u) }

// NeutralizeReleaseNotes is release notes as a pull request body shows them: one line of HTML in which no @mention
// notifies anyone & no issue reference or address links back to an upstream repository, with code left as written.
func NeutralizeReleaseNotes(body string) string { return src.Neutralize(body) }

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
	StageFind      = src.StageFind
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
	// DeferLimit is the limit on new pull requests that deferred an update, see SkipDeferred.
	DeferLimit = src.DeferLimit
	// Limits are a repo's limits on new pull requests, as reconciliation sees them.
	Limits = src.Limits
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

	UpdateNewVersion   = src.UpdateNewVersion
	UpdateDoupChanged  = src.UpdateDoupChanged
	UpdateBehind       = src.UpdateBehind
	UpdatePairChanged  = src.UpdatePairChanged
	UpdateGroupChanged = src.UpdateGroupChanged

	SkipForeign  = src.SkipForeign
	SkipClosed   = src.SkipClosed
	SkipUpToDate = src.SkipUpToDate
	SkipDeferred = src.SkipDeferred
	SkipHeldBack = src.SkipHeldBack

	DeferMaxOpen       = src.DeferMaxOpen
	DeferMaxNewPerHour = src.DeferMaxNewPerHour

	CloseNoLongerUsed = src.CloseNoLongerUsed
	CloseUpToDate     = src.CloseUpToDate
	CloseNotNeeded    = src.CloseNotNeeded
	CloseGrouped      = src.CloseGrouped
	CloseGroupEmpty   = src.CloseGroupEmpty
	CloseGroupGone    = src.CloseGroupGone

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
	// NotAPullRequestURLError fails a rebase given something that isn't an http or https URL.
	NotAPullRequestURLError = src.NotAPullRequestURLError
	// NoRepoForPullRequestError fails a rebase whose pull request URL belongs to no repo of the bot config.
	NoRepoForPullRequestError = src.NoRepoForPullRequestError
	// PullRequestNotFoundError fails a rebase's repo when its URL isn't one of the repo's open doup pull requests.
	PullRequestNotFoundError = src.PullRequestNotFoundError
	// PullRequestUndecidedError fails a rebase's repo when doup can't tell whether its pull request is still wanted.
	PullRequestUndecidedError = src.PullRequestUndecidedError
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
	// TaskStarted, TaskProgress & TaskFinished report slow work, see ADR-0042.
	TaskStarted  = src.TaskStarted
	TaskProgress = src.TaskProgress
	TaskFinished = src.TaskFinished
	TaskID       = src.TaskID
	TaskKind     = src.TaskKind
	TaskUnit     = src.TaskUnit
	// ActionPlanned, ActionStarted, ActionStep, ToolStarted, ActionOutput, ToolFinished & ActionFinished report an
	// action, its steps & its tools, see ADR-0044.
	ActionPlanned  = src.ActionPlanned
	ActionStarted  = src.ActionStarted
	ActionStep     = src.ActionStep
	ToolStarted    = src.ToolStarted
	ToolFinished   = src.ToolFinished
	ActionOutput   = src.ActionOutput
	ActionFinished = src.ActionFinished
	ActionID       = src.ActionID
	Step           = src.Step
	OutputSource   = src.OutputSource
	RepoFinished   = src.RepoFinished
	RunFinished    = src.RunFinished
)

// An update's steps, & where an output line came from.
const (
	StepWorktree    = src.StepWorktree
	StepStart       = src.StepStart
	StepApply       = src.StepApply
	StepCommit      = src.StepCommit
	StepPush        = src.StepPush
	StepNotes       = src.StepNotes
	StepPullRequest = src.StepPullRequest

	OutputTool   = src.OutputTool
	OutputPlugin = src.OutputPlugin
)

// The kinds & units of tasks.
const (
	TaskPull     = src.TaskPull
	TaskPullPart = src.TaskPullPart
	TaskLookup   = src.TaskLookup

	UnitNone  = src.UnitNone
	UnitBytes = src.UnitBytes
	UnitCount = src.UnitCount
)

// Plugins, as the pipeline uses them. Options.Plugins swaps the default, doup_host backed loader for another.
type (
	PluginLoader       = src.PluginLoader
	Platform           = src.Platform
	Ecosystem          = src.Ecosystem
	PlatformContainer  = src.PlatformContainer
	EcosystemContainer = src.EcosystemContainer
	NotesContainer     = src.NotesContainer
	// Workspace is what an ecosystem container works on, with the observer of a writable one's tools.
	Workspace         = src.Workspace
	ContainerObserver = src.ContainerObserver
	ToolObserver      = src.ToolObserver
)

// Locking.
type (
	// LockOptions configure locking.
	LockOptions = src.LockOptions
	// LockReport is what locking did.
	LockReport = src.LockReport
	// LockedPlugin is a plugin as locked.
	LockedPlugin = src.LockedPlugin
	// LockRemoved is a lock entry no plugin uses any more, so locking removed it.
	LockRemoved = src.LockRemoved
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

	UnremovablePluginError  = src.UnremovablePluginError
	LastEcosystemError      = src.LastEcosystemError
	RuleNamesEcosystemError = src.RuleNamesEcosystemError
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

// DiscoverInit finds the repo checked out at, or above, dir (the current dir when empty): its root, origin, platform,
// ecosystems & existing config, without changing it. A repo without an origin is still discovered. It fails with a
// doupgit.NotARepoError outside a working tree.
func DiscoverInit(ctx context.Context, dir string) (*InitDiscovery, error) {
	return src.DiscoverInit(ctx, dir)
}

// Init sets up the discovered repo as planned: it pins every plugin to its highest release, renders the repo config &
// any CI files, & locks the config before writing anything. Then it writes `doup.yaml`, removes any other repo config
// at the root, writes the CI files & writes `doup.lock`, in that order.
func Init(ctx context.Context, opts InitOptions) (*InitReport, error) { return src.Init(ctx, opts) }

// IsRelease reports whether version is a released doup version, eg: `0.2.0` but not `0.0.0-dev` or `0.2.0-rc.1`.
func IsRelease(version string) bool { return src.IsRelease(version) }

// DetectPlatform is the official platform whose hosts include location's host, nil for none or a nil location.
func DetectPlatform(location *doupgit.RemoteLocation) *PlatformInfo {
	return src.DetectPlatform(location)
}

// DetectEcosystems are the official ecosystems with a manifest among files (relative to the root, with `/`).
func DetectEcosystems(files []string) []DetectedEcosystem { return src.DetectEcosystems(files) }

// ValidateRepository checks repository is an `owner/name`, each of letters, digits, `-`, `_` & `.`.
func ValidateRepository(repository string) error { return src.ValidateRepository(repository) }

// ValidateAPIURL checks apiURL is an absolute `http` or `https` URL.
func ValidateAPIURL(apiURL string) error { return src.ValidateAPIURL(apiURL) }

// ValidateTimeZone checks timeZone is a known IANA time zone, from Go's time zone database.
func ValidateTimeZone(timeZone string) error { return src.ValidateTimeZone(timeZone) }

// ValidateCron checks cron is a standard 5 field cron expression.
func ValidateCron(cron string) error { return src.ValidateCron(cron) }

// SpreadMinute is a minute past the hour, 0 to 59, derived from repository (`owner/name`), stable & spread.
func SpreadMinute(repository string) int { return src.SpreadMinute(repository) }

// DefaultAPIURL is the REST API a GitHub Enterprise Server at host usually serves, `https://<host>/api/v3`.
func DefaultAPIURL(host string) string { return src.DefaultAPIURL(host) }

// ParseActionsRef reads a reference to a GitHub Actions secret or variable from `NAME`, `secrets.NAME` or
// `vars.NAME`, any of them optionally as an expression `${{ ... }}`.
func ParseActionsRef(text string) (ActionsRef, error) { return src.ParseActionsRef(text) }

// FindGitHubApp is the GitHub App an existing workflow of the repo at root already mints tokens for, nil for none.
func FindGitHubApp(root string) *GitHubApp { return src.FindGitHubApp(root) }

// ExistingGitHubWorkflow is the workflow that runs doup already at the root, `.github/workflows/doup.yaml` or
// `.github/workflows/doup.yml`, "" when there's neither.
func ExistingGitHubWorkflow(root string) string { return src.ExistingGitHubWorkflow(root) }

// Setting up a repo.
type (
	// InitDiscovery is what DiscoverInit found about a checked out repo.
	InitDiscovery = src.InitDiscovery
	// InitOptions configure setting up a repo.
	InitOptions = src.InitOptions
	// InitPlan is how a repo is set up.
	InitPlan = src.InitPlan
	// InitPlatform is a platform & the settings it was set up with, eg: GitHubSettings.
	InitPlatform = src.InitPlatform
	// InitReport is what setting up a repo did.
	InitReport = src.InitReport
	// PlatformInfo is an official platform plugin, & the hosts whose repos it is detected for.
	PlatformInfo = src.PlatformInfo
	// EcosystemInfo is an official ecosystem plugin, & the manifests that give it away.
	EcosystemInfo = src.EcosystemInfo
	// DetectedEcosystem is an ecosystem found in a repo, & the manifests that gave it away.
	DetectedEcosystem = src.DetectedEcosystem
	// LocalSecret is a bot secret a local run of doup needs, eg: the token to reach the platform's API.
	LocalSecret = src.LocalSecret
	// Schedule is how often doup runs in CI.
	Schedule = src.Schedule
	// ScheduleKind is how often a Schedule runs.
	ScheduleKind = src.ScheduleKind
	// GitHubSettings set up GitHub.
	GitHubSettings = src.GitHubSettings
	// GitHubActions is how a GitHub Actions workflow runs doup.
	GitHubActions = src.GitHubActions
	// GitHubApp is a GitHub App a workflow mints a token for.
	GitHubApp = src.GitHubApp
	// ActionsRef is a GitHub Actions secret or configuration variable.
	ActionsRef = src.ActionsRef

	UnknownEcosystemError = src.UnknownEcosystemError
	NotAReleaseError      = src.NotAReleaseError
	UnreadableLockError   = src.UnreadableLockError
	InitWriteError        = src.InitWriteError
)

const (
	ScheduleDaily  = src.ScheduleDaily
	ScheduleWeekly = src.ScheduleWeekly
	ScheduleHourly = src.ScheduleHourly
	ScheduleCustom = src.ScheduleCustom

	// InitConfigName is the repo config Init writes, `doup.yaml`.
	InitConfigName = src.InitConfigName
	// GitHubWorkflowPath is where the GitHub Actions workflow that runs doup is written, relative to the repo's root.
	GitHubWorkflowPath = src.GitHubWorkflowPath
)

var (
	// Platforms are the official platform plugins.
	Platforms = src.Platforms
	// Ecosystems are the official ecosystem plugins.
	Ecosystems = src.Ecosystems

	// ErrNoInitPlatform is returned by Init for a plan without a platform.
	ErrNoInitPlatform = src.ErrNoInitPlatform
	// ErrNoInitEcosystems is returned by Init for a plan without ecosystems.
	ErrNoInitEcosystems = src.ErrNoInitEcosystems
	// ErrNoInitDiscovery is returned by Init without a discovery.
	ErrNoInitDiscovery = src.ErrNoInitDiscovery
)
