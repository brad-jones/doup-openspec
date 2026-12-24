package src

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Messages never include a config value, as it may be a (resolved) secret. Errors that wrap another one (eg:
// FileError) include its message after their own & unwrap to it, so errors.As/errors.Is see the whole chain.

// ErrNoSource is returned by Save for a config that was not loaded from a file, eg: the Merged view of Load.
var ErrNoSource = errors.New("config has no source path, use ToFile instead")

// FileError wraps any parse, validation or hydration failure with the file it came from.
type FileError struct {
	Path string
	Err  error
}

func (e *FileError) Error() string { return fmt.Sprintf("invalid config file %q: %v", e.Path, e.Err) }
func (e *FileError) Unwrap() error { return e.Err }

// UnsupportedExtensionError is returned for a config file that is not `.json`, `.yaml` or `.yml`.
type UnsupportedExtensionError struct {
	Path string
}

func (e *UnsupportedExtensionError) Error() string {
	return fmt.Sprintf("unsupported config file extension: %q", e.Path)
}

// SchemaError is why a config does not match its schema. It says where the violation is (a JSON pointer) but never
// what the offending value is, as it may be a secret, eg: a password resolved from `${env:...}`.
type SchemaError struct {
	// Pointer is the JSON pointer of the value that violates the schema, eg: `/repos/0/auth`. Empty for the whole
	// config.
	Pointer string
	Message string
}

func (e *SchemaError) Error() string {
	if e.Pointer == "" {
		return "config does not match its schema: " + e.Message
	}
	return fmt.Sprintf("config does not match its schema: %s (at %q)", e.Message, e.Pointer)
}

// InvalidEnvVarError is returned for an env var whose name is not a valid config path. Its value is left out, as it
// may be a secret.
type InvalidEnvVarError struct {
	Name string
}

func (e *InvalidEnvVarError) Error() string {
	return fmt.Sprintf("env var %q is not a valid config path: segments are separated by `__` "+
		"and must not be empty, or start or end with `_`", e.Name)
}

// UnsetEnvVarError is returned for a `${env:NAME}` reference, without a default, to a var that is not set.
type UnsetEnvVarError struct {
	Name string
	// Pointer is the JSON pointer of the value holding the reference, eg: `/repos/0/auth/pass`.
	Pointer string
}

func (e *UnsetEnvVarError) Error() string {
	return fmt.Sprintf("env var %q is not set, it is referenced by the config at %q "+
		"(use `${env:%s:-default}` to make it optional)", e.Name, e.Pointer, e.Name)
}

// EnvVarNotAllowedError is returned for a `${env:NAME}` reference, without a default, to a var that may not be
// referenced, see WithEnvAllow (eg: the bot config's `repo_env`).
type EnvVarNotAllowedError struct {
	Name    string
	Pointer string
}

func (e *EnvVarNotAllowedError) Error() string {
	return fmt.Sprintf("env var %q may not be referenced by the config at %q "+
		"(for a repo config, the bot config's `repo_env` must allow it)", e.Name, e.Pointer)
}

// InvalidInterpolationError is returned for a malformed `${env:...}` or `${secret:...}` reference. The value itself
// is left out, as it may hold a secret.
type InvalidInterpolationError struct {
	Pointer string
	Reason  string
}

func (e *InvalidInterpolationError) Error() string {
	return fmt.Sprintf("invalid reference in the config at %q: %s", e.Pointer, e.Reason)
}

// SSHKeyNotFoundError is returned for a `key_path` found nowhere it was looked for.
type SSHKeyNotFoundError struct {
	// Path is the `key_path` as written.
	Path string
	// Searched is every place it was looked for, in order.
	Searched []string
}

func (e *SSHKeyNotFoundError) Error() string {
	quoted := make([]string, len(e.Searched))
	for i, path := range e.Searched {
		quoted[i] = fmt.Sprintf("%q", path)
	}
	return fmt.Sprintf("key file %q not found, looked for %s", e.Path, strings.Join(quoted, " and "))
}

// InvalidSSHKeyError is returned for an SSH key that is not an OpenSSH private key. Path is where it was read from,
// empty for an inline `key`.
type InvalidSSHKeyError struct {
	Path string
	Err  error
}

func (e *InvalidSSHKeyError) Error() string {
	return fmt.Sprintf("%s is not a valid OpenSSH private key: %v", keyLabel(e.Path), e.Err)
}
func (e *InvalidSSHKeyError) Unwrap() error { return e.Err }

// EncryptedSSHKeyError is returned for an SSH key protected by a passphrase. Path is where it was read from, empty
// for an inline `key`.
type EncryptedSSHKeyError struct {
	Path string
}

func (e *EncryptedSSHKeyError) Error() string {
	return keyLabel(e.Path) + " must not be protected by a passphrase"
}

func keyLabel(path string) string {
	if path == "" {
		return "key"
	}
	return fmt.Sprintf("key file %q", path)
}

// InvalidPluginRefError is returned for a plugin `use` that is not a valid reference. Use is the reference as
// written, which is never a secret as `${env:...}` is not allowed in it.
type InvalidPluginRefError struct {
	Use    string
	Reason string
}

func (e *InvalidPluginRefError) Error() string {
	return fmt.Sprintf("invalid plugin reference %q: %s", e.Use, e.Reason)
}

// ScriptNotFoundError is returned for a script plugin that is not an existing regular file.
type ScriptNotFoundError struct {
	Use  string
	Path string
}

func (e *ScriptNotFoundError) Error() string {
	return fmt.Sprintf("script plugin %q not found, expected a file at %q", e.Use, e.Path)
}

// ScriptOutsideRepoError is returned for a script plugin that resolves, after following symlinks, to a path outside
// the repository.
type ScriptOutsideRepoError struct {
	Use string
}

func (e *ScriptOutsideRepoError) Error() string {
	return fmt.Sprintf("script plugin %q must be inside the repository", e.Use)
}

// UnsupportedScriptError is returned for a script plugin whose extension doesn't say which language it is in.
type UnsupportedScriptError struct {
	Use string
	Ext string
}

func (e *UnsupportedScriptError) Error() string {
	return fmt.Sprintf("script plugin %q is not supported: %q scripts must be one of %s",
		e.Use, e.Ext, strings.Join(supportedScriptExtensions(), ", "))
}

// InvalidScriptRuntimeError is returned for a bot config's `script_runtimes` image that is not an image reference
// with a `/` in its name, or that is a version range.
type InvalidScriptRuntimeError struct {
	// Language is the runtime's key in `script_runtimes`, eg: `typescript`.
	Language ScriptLanguage
	Reason   string
}

func (e *InvalidScriptRuntimeError) Error() string {
	return fmt.Sprintf("invalid image for `script_runtimes.%s`: %s", e.Language, e.Reason)
}

// DuplicatePluginNameError is returned when two plugins of a repo config have the same name, whether it comes from an
// `id` or is derived from `use`. It names both, by their JSON pointers.
type DuplicatePluginNameError struct {
	Name string
	// First & Second are the clashing plugins, in config order, eg: `/ecosystems/0` & `/ecosystems/1`.
	First, Second string
	// withoutID is set when either plugin has no `id`, so its name was derived from `use`.
	withoutID bool
}

func (e *DuplicatePluginNameError) Error() string {
	msg := fmt.Sprintf("the plugins at %q & %q are both named %q, every plugin's name must be unique",
		e.First, e.Second, e.Name)
	if e.withoutID {
		msg += ", give each repeated plugin a distinct `id`"
	}
	return msg
}

// UnknownRuleEcosystemError is returned when a dependency rule's `match.ecosystems` names an ecosystem the repo config
// has no plugin for.
type UnknownRuleEcosystemError struct {
	// Rule is the rule's index in `dependency_rules`.
	Rule int
	// Name is the ecosystem it names.
	Name string
}

func (e *UnknownRuleEcosystemError) Error() string {
	return fmt.Sprintf("dependency rule %d (at %q) names the ecosystem %q, but no ecosystem plugin of the config is "+
		"named that", e.Rule, "/dependency_rules/"+strconv.Itoa(e.Rule)+"/match/ecosystems", e.Name)
}

// UnsupportedLockVersionError is returned for a lock file written in a format this doup doesn't know.
type UnsupportedLockVersionError struct {
	Version int64
}

func (e *UnsupportedLockVersionError) Error() string {
	return fmt.Sprintf("lock file version %d is not supported, it was probably written by a newer doup", e.Version)
}

// UnknownSecretError is returned for a `${secret:NAME}` the bot config does not have.
type UnknownSecretError struct {
	Name   string
	Plugin string
	// Pointer is the JSON pointer of the value holding the reference, eg: `/with/github_token`.
	Pointer string
}

func (e *UnknownSecretError) Error() string {
	return fmt.Sprintf("secret %q, referenced by plugin %q at %q, is not one of the bot config's `secrets`",
		e.Name, e.Plugin, e.Pointer)
}

// SecretsNeedNetworkError is returned for a plugin that references secrets with `network: false`.
type SecretsNeedNetworkError struct {
	Plugin string
	// Pointer is the JSON pointer of the first reference, eg: `/with/github_token`.
	Pointer string
}

func (e *SecretsNeedNetworkError) Error() string {
	return fmt.Sprintf("plugin %q references a secret at %q, so it needs network access, but its `network` is false",
		e.Plugin, e.Pointer)
}

// InvalidNetworkRuleError is returned for a network rule that does not parse, see doupnetrule.ParseRule.
type InvalidNetworkRuleError struct {
	// Pointer is the JSON pointer of the rule, eg: `/network/deny/0`.
	Pointer string
	Err     error
}

func (e *InvalidNetworkRuleError) Error() string {
	return fmt.Sprintf("invalid network rule in the config at %q: %v", e.Pointer, e.Err)
}
func (e *InvalidNetworkRuleError) Unwrap() error { return e.Err }
