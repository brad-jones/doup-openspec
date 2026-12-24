package src

import (
	_ "embed"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
)

//go:embed schemas/bot.schema.json
var botSchema []byte

var botKind = &fileKind{
	names:     []string{"doupbot.json", "doupbot.yaml", "doupbot.yml"},
	envPrefix: "DOUP_BOT",
	schema:    compileSchema("bot.schema.json", botSchema),
}

// DoupBotConfigFile is the configuration to bootstrap the doup dependency updater bot.
type DoupBotConfigFile struct {
	// SchemaURI is `$schema`, kept so it round trips.
	SchemaURI string `json:"$schema,omitzero"`

	// Auth is shared by every repo that has none of its own, see DoupBotAuth. In ViewResolved it has already been
	// copied into those repos' Auth.
	Auth *DoupBotAuth `json:"auth,omitzero"`

	// Concurrency limits how much work doup does at once.
	Concurrency Concurrency `json:"concurrency,omitzero"`

	// RepoEnv is which env vars the doup config of each repo may reference with `${env:...}`.
	RepoEnv RepoEnv `json:"repo_env,omitzero"`

	// Secrets that plugins may use without ever seeing them, by name. A repo's doup config references one in a
	// plugin's `with` as `${secret:NAME}`.
	Secrets BotSecrets `json:"secrets,omitempty"`

	// Network access shared by every plugin of every repo.
	Network BotNetwork `json:"network,omitzero"`

	// Proxy is the proxy every plugin reaches the network through.
	Proxy ProxyConfig `json:"proxy,omitzero"`

	// ScriptRuntimes are the images script plugins run in, by language, see TypeScriptImage.
	ScriptRuntimes ScriptRuntimes `json:"script_runtimes,omitzero"`

	// Repos are the git repositories that the bot will update.
	Repos []DoupBotRepo `json:"repos"`

	source string
}

func (*DoupBotConfigFile) kind() *fileKind { return botKind }

// Source is the path the config was loaded from, empty if it wasn't loaded from a file.
func (c *DoupBotConfigFile) Source() string { return c.source }

func (c *DoupBotConfigFile) setSource(path string) { c.source = path }

// Save writes the config back to the file it was loaded from, see the README. Fails with ErrNoSource if it wasn't
// loaded from a file.
func (c *DoupBotConfigFile) Save() error { return save(c, c.source) }

// TypeScriptImage is the image TypeScript & JavaScript script plugins run in: `script_runtimes.typescript`, or
// DefaultTypeScriptRuntime when it is not set.
func (c *DoupBotConfigFile) TypeScriptImage() string { return c.ScriptRuntimes.TypeScriptImage() }

// ToFile writes the config to path, as JSON or YAML depending on its extension.
func (c *DoupBotConfigFile) ToFile(path string) error { return toFile(c, path) }

// ToJSON serializes the config as JSON.
func (c *DoupBotConfigFile) ToJSON() ([]byte, error) { return toJSON(c) }

// ToYAML serializes the config as YAML.
func (c *DoupBotConfigFile) ToYAML() ([]byte, error) { return toYAML(c) }

// hydrate fills in defaults, reads any `key_path` into `key`, checks every SSH key is a usable OpenSSH key, every
// network rule is valid & every script runtime is an image.
func (c *DoupBotConfigFile) hydrate(baseDir string, view View) error {
	c.Concurrency = c.Concurrency.withDefaults()

	for _, name := range slices.Sorted(maps.Keys(c.Secrets)) {
		if err := checkRules(c.Secrets[name].Hosts, "/secrets/"+escapePointer(name)+"/hosts", view); err != nil {
			return err
		}
	}
	if err := checkRules(c.Network.Allow, "/network/allow", view); err != nil {
		return err
	}
	if err := checkRules(c.Network.Deny, "/network/deny", view); err != nil {
		return err
	}
	if err := c.ScriptRuntimes.check(view); err != nil {
		return err
	}

	if c.Auth != nil && c.Auth.SSH != nil {
		if err := c.Auth.SSH.hydrate(baseDir, view); err != nil {
			return err
		}
	}
	for _, repo := range c.Repos {
		if repo.Auth != nil && repo.Auth.SSH != nil {
			if err := repo.Auth.SSH.hydrate(baseDir, view); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkBot has nothing to check, a bot config does not refer to another config.
func (c *DoupBotConfigFile) checkBot(*DoupBotConfigFile) error { return nil }

// LogValue logs the config without anything secret in it: no secret values & no repo credentials.
func (c DoupBotConfigFile) LogValue() slog.Value {
	origins := make([]string, len(c.Repos))
	for i, repo := range c.Repos {
		origins[i] = repo.Origin
	}
	return slog.GroupValue(
		slog.Any("repos", origins),
		slog.Any("concurrency", c.Concurrency),
		slog.Any("repo_env", c.RepoEnv),
		slog.Any("secrets", c.Secrets),
		slog.Any("network", c.Network),
		slog.Any("proxy", c.Proxy),
		slog.Any("script_runtimes", c.ScriptRuntimes),
	)
}

// applyDefaults gives every repo without an auth of its own the shared auth for its kind of origin, if there is one.
func (c *DoupBotConfigFile) applyDefaults() {
	if c.Auth == nil {
		return
	}
	for i := range c.Repos {
		if c.Repos[i].Auth == nil {
			c.Repos[i].Auth = c.Auth.ForOrigin(c.Repos[i].Origin)
		}
	}
}

// LoadBotOrDefault is Load for the bot config, except that a config with no repos is fine when no config file is
// found, rather than a schema error. So the file is optional, while `DOUP_BOT_*` env vars (eg: concurrency) still
// apply. For running doup against a local repo, which needs no repos.
func LoadBotOrDefault(opts ...Option) (*Loaded[DoupBotConfigFile], error) {
	o := newOptions(opts)
	env, err := layeredEnvValue(o.environ(), botKind.envPrefix, o.scope)
	if err != nil {
		return nil, err
	}
	path, err := LocateFile[DoupBotConfigFile](o.startDir)
	if err != nil {
		return nil, err
	}
	if envMap, _ := env.(map[string]any); path != "" || envMap["repos"] != nil {
		return load[DoupBotConfigFile](o, env)
	}

	// The schema demands a repo, so one stands in while the env is validated & is then dropped.
	placeholder := map[string]any{"repos": []any{map[string]any{"origin": "https://localhost/placeholder.git"}}}
	merged, err := resolved[DoupBotConfigFile](mergeValues(placeholder, env), o.startDir, o)
	if err != nil {
		return nil, err
	}
	merged.Repos = nil
	return &Loaded[DoupBotConfigFile]{Merged: merged}, nil
}

// DefaultTypeScriptRuntime is the image TypeScript & JavaScript script plugins run in when the bot config's
// `script_runtimes.typescript` is not set.
const DefaultTypeScriptRuntime = "docker.io/oven/bun:1-slim"

// ScriptRuntimes are the images script plugins run in, by language. An image is never locked: a tag runs whatever the
// registry has under it, & a digest pins it.
type ScriptRuntimes struct {
	// TypeScript is the image TypeScript & JavaScript script plugins run in, empty for DefaultTypeScriptRuntime. It
	// must provide `bun` (1.1 or later) on its `PATH`.
	TypeScript string `json:"typescript,omitzero"`
}

// IsZero reports whether every runtime is its default, so it can be left out.
func (r ScriptRuntimes) IsZero() bool { return r.TypeScript == "" }

// TypeScriptImage is the image TypeScript & JavaScript script plugins run in: TypeScript, or DefaultTypeScriptRuntime
// when it is empty. It is normalized as an image reference a container runtime takes, eg: `oven/bun@latest`, an exact
// tag after `@` as a plugin's `use` may write it, is `oven/bun:latest`.
func (r ScriptRuntimes) TypeScriptImage() string {
	if r.TypeScript == "" {
		return DefaultTypeScriptRuntime
	}
	ref, err := ParsePluginRef(r.TypeScript, RoleEcosystem)
	if err != nil || ref.Image == nil || ref.Image.Range != nil {
		return r.TypeScript // Loading refuses these, see check.
	}
	return ref.Image.String()
}

// check checks every runtime is an image reference with a `/` in its name & no version range. In ViewLiteral, one
// that uses `${env:...}` is left alone, as it is not resolved yet.
func (r ScriptRuntimes) check(view View) error {
	use := r.TypeScript
	if use == "" || (view == ViewLiteral && hasRefs(use)) {
		return nil
	}
	fail := func(reason string) error {
		return &InvalidScriptRuntimeError{Language: LanguageTypeScript, Reason: reason}
	}
	if strings.HasPrefix(use, "./") || strings.HasPrefix(use, "../") {
		return fail("it must be an image, not a script")
	}
	name, _, _ := strings.Cut(use, "@")
	if i := strings.LastIndexByte(name, ':'); i >= 0 && !strings.Contains(name[i:], "/") {
		name = name[:i]
	}
	if !strings.Contains(name, "/") {
		return fail("the image needs a `/` in its name, eg: `oven/bun`, as a name without one is an official doup " +
			"plugin's short name")
	}
	ref, err := ParsePluginRef(use, RoleEcosystem)
	if invalid := (*InvalidPluginRefError)(nil); errors.As(err, &invalid) {
		return fail(invalid.Reason)
	}
	if err != nil {
		return err
	}
	if ref.Image.Range != nil {
		return fail("it can't be a version range, give a tag, a digest or both")
	}
	return nil
}

// Concurrency limits how much work doup does at once, see the schema for what each limit covers. Every limit is 1
// or more once loaded, a 0 being filled in with its default.
type Concurrency struct {
	// Repos is the maximum number of repos updated at once.
	Repos int `json:"repos"`

	// PluginCalls is the maximum number of plugin calls in flight at once, per repo.
	PluginCalls int `json:"plugin_calls"`

	// ApplyUpdates is the maximum number of dependency updates applied at once, across every repo.
	ApplyUpdates int `json:"apply_updates"`

	// GitOperations is the maximum number of git operations that reach a repo's remote at once (eg: fetches, pushes),
	// per repo.
	GitOperations int `json:"git_operations"`
}

// DefaultConcurrency is the limits used when none are given.
func DefaultConcurrency() Concurrency {
	return Concurrency{Repos: 4, PluginCalls: 8, ApplyUpdates: 2, GitOperations: 4}
}

// IsZero reports whether every limit is its default, so it can be left out.
func (c Concurrency) IsZero() bool {
	return c.withDefaults() == DefaultConcurrency()
}

func (c Concurrency) withDefaults() Concurrency {
	defaults := DefaultConcurrency()
	for _, limit := range []struct{ value, fallback *int }{
		{&c.Repos, &defaults.Repos},
		{&c.PluginCalls, &defaults.PluginCalls},
		{&c.ApplyUpdates, &defaults.ApplyUpdates},
		{&c.GitOperations, &defaults.GitOperations},
	} {
		if *limit.value == 0 {
			*limit.value = *limit.fallback
		}
	}
	return c
}

const allowAny = "allow_any"

// RepoEnv is which env vars the doup config of each repo may reference with `${env:...}`. Written as `allow_any` or a
// list of names.
//
// A repo's config is written by anyone who can commit to the repo, while the bot's env may hold secrets for every repo
// (eg: their auth). So by default (the zero value) a repo's config may reference no env vars at all, see
// WithEnvAllow. The bot config itself is trusted & may always reference any.
type RepoEnv struct {
	// AllowAny allows every env var, accepting that anyone who can commit to a repo can read every secret the bot has.
	AllowAny bool

	// Names are the only env vars allowed, sorted.
	Names []string
}

// Allows reports whether a repo's config may reference the env var name.
func (r RepoEnv) Allows(name string) bool {
	return r.AllowAny || slices.Contains(r.Names, name)
}

// IsZero reports whether no env vars are allowed, so it can be left out.
func (r RepoEnv) IsZero() bool {
	return !r.AllowAny && len(r.Names) == 0
}

func (r RepoEnv) MarshalJSON() ([]byte, error) {
	if r.AllowAny {
		return json.Marshal(allowAny)
	}
	return json.Marshal(slices.Sorted(slices.Values(r.Names)))
}

func (r *RepoEnv) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if dec.PeekKind() == '"' {
		var keyword string
		if err := json.UnmarshalDecode(dec, &keyword); err != nil {
			return err
		}
		if keyword != allowAny {
			return fmt.Errorf("repo_env must be %q or a list of names", allowAny)
		}
		*r = RepoEnv{AllowAny: true}
		return nil
	}
	var names []string
	if err := json.UnmarshalDecode(dec, &names); err != nil {
		return err
	}
	slices.Sort(names)
	*r = RepoEnv{Names: slices.Compact(names)}
	return nil
}

// DoupBotRepo is a git repository the bot updates.
type DoupBotRepo struct {
	// Origin is the git origin URL (https or ssh). With no auth, doup assumes git is already configured correctly.
	Origin string `json:"origin"`

	// Auth is how to authenticate against the origin. When nil, the config's shared DoupBotAuth for the origin's kind
	// is used, if there is one.
	Auth *DoupBotRepoAuth `json:"auth,omitzero"`
}

// DoupBotAuth is the auth shared by every repo that has no auth of its own: a repo with an `http(s)://` origin uses
// HTTPS & any other repo SSH. A repo's own auth always replaces it whole.
type DoupBotAuth struct {
	HTTPS *HTTPSAuth `json:"https,omitzero"`
	SSH   *SSHAuth   `json:"ssh,omitzero"`
}

// ForOrigin returns (a copy of) the auth that a repo at origin, with none of its own, uses. Nil when there is none.
func (a *DoupBotAuth) ForOrigin(origin string) *DoupBotRepoAuth {
	if a == nil {
		return nil
	}
	if strings.HasPrefix(origin, "https://") || strings.HasPrefix(origin, "http://") {
		if a.HTTPS == nil {
			return nil
		}
		https := *a.HTTPS
		return &DoupBotRepoAuth{HTTPS: &https}
	}
	if a.SSH == nil {
		return nil
	}
	ssh := *a.SSH
	return &DoupBotRepoAuth{SSH: &ssh}
}

// DoupBotRepoAuth is how a single repo authenticates. Exactly one of HTTPS (for an `http(s)://` origin) or SSH (any
// other origin) is set. Written flat, eg: `{user: u, pass: p}` or `{key_path: /k}`.
type DoupBotRepoAuth struct {
	HTTPS *HTTPSAuth
	SSH   *SSHAuth
}

func (a DoupBotRepoAuth) MarshalJSON() ([]byte, error) {
	switch {
	case a.HTTPS != nil:
		return json.Marshal(a.HTTPS)
	case a.SSH != nil:
		return json.Marshal(a.SSH)
	}
	return nil, errors.New("repo auth needs https or ssh")
}

func (a *DoupBotRepoAuth) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	value, err := dec.ReadValue()
	if err != nil {
		return err
	}
	var probe struct {
		User *string `json:"user"`
		Pass *string `json:"pass"`
	}
	if err := json.Unmarshal(value, &probe); err != nil {
		return err
	}
	*a = DoupBotRepoAuth{}
	if probe.User != nil || probe.Pass != nil {
		a.HTTPS = new(HTTPSAuth)
		return json.Unmarshal(value, a.HTTPS, dec.Options())
	}
	a.SSH = new(SSHAuth)
	return json.Unmarshal(value, a.SSH, dec.Options())
}

// HTTPSAuth holds basic credentials for an HTTPS origin.
type HTTPSAuth struct {
	User string `json:"user"`
	Pass string `json:"pass"`
}

// SSHAuth holds a private key for an SSH origin, in OpenSSH format (`-----BEGIN OPENSSH PRIVATE KEY-----`) & without
// a passphrase. Once loaded Key is always set, even when it was given as a KeyPath, which is then kept so that it
// round trips as a path. Only one of the two is ever written out.
type SSHAuth struct {
	Key     string `json:"key,omitzero"`
	KeyPath string `json:"key_path,omitzero"`
}

func (a SSHAuth) MarshalJSON() ([]byte, error) {
	switch {
	case a.KeyPath != "":
		return json.Marshal(map[string]string{"key_path": a.KeyPath})
	case a.Key != "":
		return json.Marshal(map[string]string{"key": a.Key})
	}
	return nil, errors.New("ssh auth needs a key or a key_path")
}

// hydrate reads any KeyPath into Key and checks the key is a usable OpenSSH key. In ViewLiteral, a key or path that
// uses `${env:...}` is left alone, as it is not resolved yet.
func (a *SSHAuth) hydrate(baseDir string, view View) error {
	if view == ViewLiteral && (hasRefs(a.Key) || hasRefs(a.KeyPath)) {
		return nil
	}
	var path string
	if a.KeyPath != "" {
		var err error
		if path, a.Key, err = readKey(a.KeyPath, baseDir); err != nil {
			return err
		}
	}
	return validateOpenSSHKey(a.Key, path)
}
