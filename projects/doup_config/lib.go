// Package doupconfig loads, validates & saves doup's config files: the bot config, the repo config & the repo's lock
// file. See README.md.
package doupconfig

import (
	"github.com/brad-jones/doup-openspec/projects/doup_config/src"
)

const (
	ViewLiteral  = src.ViewLiteral
	ViewResolved = src.ViewResolved

	RepoEnvPrefixBase     = src.RepoEnvPrefixBase
	ImplicitEcosystemName = src.ImplicitEcosystemName

	DefaultMaxOpen       = src.DefaultMaxOpen
	DefaultMaxNewPerHour = src.DefaultMaxNewPerHour
	LockFileName         = src.LockFileName
	LockFileVersion      = src.LockFileVersion

	OfficialNamespace = src.OfficialNamespace

	RolePlatform  = src.RolePlatform
	RoleEcosystem = src.RoleEcosystem
	RoleNotes     = src.RoleNotes

	LanguageTypeScript = src.LanguageTypeScript
	LanguagePython     = src.LanguagePython

	OIDCProviderAzure      = src.OIDCProviderAzure
	OIDCProviderJfrog      = src.OIDCProviderJfrog
	OIDCProviderAWS        = src.OIDCProviderAWS
	OIDCProviderCloudsmith = src.OIDCProviderCloudsmith
	OIDCProviderGCP        = src.OIDCProviderGCP

	DefaultCacheMaxSize      = src.DefaultCacheMaxSize
	DefaultCacheMaxEntrySize = src.DefaultCacheMaxEntrySize

	DefaultTypeScriptRuntime = src.DefaultTypeScriptRuntime
)

// ErrNoSource is returned by Save for a config that was not loaded from a file, eg: the Merged view of Load.
var ErrNoSource = src.ErrNoSource

type (
	View                        = src.View
	ConfigFile                  = src.ConfigFile
	ConfigFilePtr[T ConfigFile] = src.ConfigFilePtr[T]
	Loaded[T ConfigFile]        = src.Loaded[T]
	Option                      = src.Option

	DoupBotConfigFile = src.DoupBotConfigFile
	Concurrency       = src.Concurrency
	RepoEnv           = src.RepoEnv
	DoupBotRepo       = src.DoupBotRepo
	DoupBotAuth       = src.DoupBotAuth
	DoupBotRepoAuth   = src.DoupBotRepoAuth
	HTTPSAuth         = src.HTTPSAuth
	SSHAuth           = src.SSHAuth
	ScriptRuntimes    = src.ScriptRuntimes

	SecretValue    = src.SecretValue
	BotSecret      = src.BotSecret
	BotSecrets     = src.BotSecrets
	OIDCProvider   = src.OIDCProvider
	OIDCCredential = src.OIDCCredential
	OIDCAzure      = src.OIDCAzure
	OIDCJfrog      = src.OIDCJfrog
	OIDCAWS        = src.OIDCAWS
	OIDCCloudsmith = src.OIDCCloudsmith
	OIDCGCP        = src.OIDCGCP

	BotNetwork    = src.BotNetwork
	ProxyConfig   = src.ProxyConfig
	ProxyCache    = src.ProxyCache
	PluginNetwork = src.PluginNetwork

	DoupRepoConfigFile = src.DoupRepoConfigFile
	DoupRepoPlugin     = src.DoupRepoPlugin
	PullRequestLimits  = src.PullRequestLimits
	DependencyRule     = src.DependencyRule
	DependencyMatch    = src.DependencyMatch

	PluginRole     = src.PluginRole
	PluginRef      = src.PluginRef
	ImageRef       = src.ImageRef
	ScriptRef      = src.ScriptRef
	ScriptLanguage = src.ScriptLanguage
	Range          = src.Range

	DoupLockFile  = src.DoupLockFile
	LockedImage   = src.LockedImage
	LockedVersion = src.LockedVersion

	FileError                   = src.FileError
	UnsupportedExtensionError   = src.UnsupportedExtensionError
	SchemaError                 = src.SchemaError
	InvalidEnvVarError          = src.InvalidEnvVarError
	UnsetEnvVarError            = src.UnsetEnvVarError
	EnvVarNotAllowedError       = src.EnvVarNotAllowedError
	InvalidInterpolationError   = src.InvalidInterpolationError
	SSHKeyNotFoundError         = src.SSHKeyNotFoundError
	InvalidSSHKeyError          = src.InvalidSSHKeyError
	EncryptedSSHKeyError        = src.EncryptedSSHKeyError
	InvalidPluginRefError       = src.InvalidPluginRefError
	ScriptNotFoundError         = src.ScriptNotFoundError
	ScriptOutsideRepoError      = src.ScriptOutsideRepoError
	UnsupportedScriptError      = src.UnsupportedScriptError
	InvalidScriptRuntimeError   = src.InvalidScriptRuntimeError
	DuplicatePluginNameError    = src.DuplicatePluginNameError
	UnknownRuleEcosystemError   = src.UnknownRuleEcosystemError
	UnsupportedLockVersionError = src.UnsupportedLockVersionError
	UnknownSecretError          = src.UnknownSecretError
	SecretsNeedNetworkError     = src.SecretsNeedNetworkError
	InvalidNetworkRuleError     = src.InvalidNetworkRuleError
)

// LocateFile walks up from startDir (default: the current dir) looking for the type's file names, returning the
// first match or "" when there is none. The nearest dir wins & earlier names win within a dir. The repo config
// searches no higher than the repo's root (the first dir containing `.git`).
func LocateFile[T ConfigFile, PT ConfigFilePtr[T]](startDir string) (string, error) {
	return src.LocateFile[T, PT](startDir)
}

// Load locates a config file & applies env overrides over it, giving both the literal & the resolved view.
func Load[T ConfigFile, PT ConfigFilePtr[T]](opts ...Option) (*Loaded[T], error) {
	return src.Load[T, PT](opts...)
}

// LoadBotOrDefault is Load for the bot config, except that a missing file with no `DOUP_BOT_REPOS__*` env vars gives
// a config with no repos rather than a schema error.
func LoadBotOrDefault(opts ...Option) (*Loaded[DoupBotConfigFile], error) {
	return src.LoadBotOrDefault(opts...)
}

// FromFile reads a JSON or YAML config file, chosen by its extension, giving the literal view.
func FromFile[T ConfigFile, PT ConfigFilePtr[T]](path string) (*T, error) {
	return src.FromFile[T, PT](path)
}

// FromJSON parses, validates & hydrates a JSON config, giving the literal view.
func FromJSON[T ConfigFile, PT ConfigFilePtr[T]](data []byte) (*T, error) {
	return src.FromJSON[T, PT](data)
}

// FromYAML parses, validates & hydrates a YAML config, giving the literal view.
func FromYAML[T ConfigFile, PT ConfigFilePtr[T]](data []byte) (*T, error) {
	return src.FromYAML[T, PT](data)
}

// FromEnv builds a config from env vars alone, giving the resolved view.
func FromEnv[T ConfigFile, PT ConfigFilePtr[T]](opts ...Option) (*T, error) {
	return src.FromEnv[T, PT](opts...)
}

// WithStartDir sets where Load starts looking for the config file, the current dir by default.
func WithStartDir(dir string) Option {
	return src.WithStartDir(dir)
}

// WithEnvScope layers env vars starting with `<scope>_` over those of the type's prefix, eg: `DOUP_REPO_0`.
func WithEnvScope(scope string) Option {
	return src.WithEnvScope(scope)
}

// WithEnvAllow limits the env vars that `${env:...}` references may name to those allow returns true for.
func WithEnvAllow(allow func(name string) bool) Option {
	return src.WithEnvAllow(allow)
}

// WithBotConfig checks a repo config's secret references against the bot config it runs under.
func WithBotConfig(bot *DoupBotConfigFile) Option {
	return src.WithBotConfig(bot)
}

// WithEnviron uses env (`KEY=VALUE` pairs) instead of the process environment.
func WithEnviron(env []string) Option {
	return src.WithEnviron(env)
}

// DefaultConcurrency is the limits used when none are given.
func DefaultConcurrency() Concurrency {
	return src.DefaultConcurrency()
}

// RepoEnvPrefix is the env prefix scoping overrides to the bot's repo at index, eg: `DOUP_REPO_0`.
func RepoEnvPrefix(index int) string {
	return src.RepoEnvPrefix(index)
}

// ParsePluginRef parses the `use` of a plugin in the given role, without looking for a script.
func ParsePluginRef(use string, role PluginRole) (PluginRef, error) {
	return src.ParsePluginRef(use, role)
}

// ResolveScript finds the script plugin use (eg: `./tools/apm.ts`) as a repo config in configDir would: its absolute
// path with symlinks resolved, or the error loading the config would give (missing, not a regular file or outside the
// repository). Its extension is not checked, parse use with ParsePluginRef for that.
func ResolveScript(configDir, use string) (string, error) {
	return src.ResolveScript(configDir, use)
}

// ParseRange parses an npm style semver range, eg: `^1.2.3`.
func ParseRange(text string) (*Range, error) {
	return src.ParseRange(text)
}

// IsExactVersion reports whether text is an exact semver version, `1.2.3` but not `v1.2.3` or `1.2`.
func IsExactVersion(text string) bool {
	return src.IsExactVersion(text)
}

// SecretRefNames returns the NAME of every `${secret:NAME}` reference in value, eg: a plugin's With, sorted & unique.
func SecretRefNames(value any) []string {
	return src.SecretRefNames(value)
}

// ReplaceSecretRefs returns a deep copy of value with every `${secret:NAME}` reference replaced by replace(NAME) &
// every `$${secret:` unescaped. value is never changed.
func ReplaceSecretRefs(value any, replace func(name string) (string, error)) (any, error) {
	return src.ReplaceSecretRefs(value, replace)
}

// ParseLock parses the contents of a lock file.
func ParseLock(data []byte) (*DoupLockFile, error) {
	return src.ParseLock(data)
}

// LoadLock reads the lock file at path, nil if there isn't one.
func LoadLock(path string) (*DoupLockFile, error) {
	return src.LoadLock(path)
}
