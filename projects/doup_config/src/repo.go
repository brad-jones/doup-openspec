package src

import (
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed schemas/repo.schema.json
var repoSchema []byte

// RepoEnvPrefixBase is the env prefix of the repo config, see RepoEnvPrefix.
const RepoEnvPrefixBase = "DOUP_REPO"

var repoKind = &fileKind{
	names:         []string{"doup.json", "doup.yaml", "doup.yml"},
	envPrefix:     RepoEnvPrefixBase,
	stopAtGitRoot: true,
	secretRefs:    true,
	schema:        compileSchema("repo.schema.json", repoSchema),
}

// DoupRepoConfigFile is the configuration found at the root of a git repo that is to be updated by doup.
type DoupRepoConfigFile struct {
	// SchemaURI is `$schema`, kept so it round trips.
	SchemaURI string `json:"$schema,omitzero"`

	// With is settings shared by every plugin, held to the same rules as a plugin's With. In ViewResolved it has been
	// merged into the With of the platform & every ecosystem key by key, a plugin's own key winning. eg: a
	// `github_token` needed by several plugins can be given once here. Plugins ignore keys they don't know.
	With map[string]any `json:"with,omitzero"`

	// Platform is the platform doup submits pull requests to, eg: github, gitlab.
	Platform DoupRepoPlugin `json:"platform"`

	// Ecosystems are the ecosystems of dependencies doup keeps up to date, eg: npm, go modules. At least one.
	Ecosystems []DoupRepoPlugin `json:"ecosystems"`

	// PullRequests limits how many new pull requests doup opens, see PullRequestLimits.
	PullRequests PullRequestLimits `json:"pull_requests,omitzero"`

	// DependencyRules pick dependency updates & say how doup treats them, in order, see DependencyRule.
	DependencyRules []DependencyRule `json:"dependency_rules,omitempty"`

	source string
}

// ImplicitEcosystemName is the name of the ecosystem plugin doup adds to every repo itself, which a dependency rule may
// name in its `match.ecosystems` though the config doesn't list it.
const ImplicitEcosystemName = "doup"

// DependencyRule picks dependency updates & says what doup does with them. Every rule matching an update applies, in
// order, so for each effect the last matching rule wins. For now its only effect is Group.
type DependencyRule struct {
	// Match picks the updates the rule applies to, nil for every update.
	Match *DependencyMatch `json:"match,omitzero"`
	// Group puts the picked updates in the group of this name, proposed in one pull request per kind of update.
	Group string `json:"group"`
}

// DependencyMatch picks updates: one must match every criterion given, & a criterion matches when any of its items
// does. A criterion left out (nil) matches every update.
type DependencyMatch struct {
	// Ecosystems are names of ecosystem plugins (see DoupRepoPlugin.Name), or ImplicitEcosystemName.
	Ecosystems []string `json:"ecosystems,omitempty"`
	// Names are whole-name patterns of dependency names: `*` matches any run of characters, `/` included, & `?` any
	// one character.
	Names []string `json:"names,omitempty"`
	// Kinds are `next` &/or `latest`.
	Kinds []string `json:"kinds,omitempty"`
}

func (*DoupRepoConfigFile) kind() *fileKind { return repoKind }

// Source is the path the config was loaded from, empty if it wasn't loaded from a file.
func (c *DoupRepoConfigFile) Source() string { return c.source }

func (c *DoupRepoConfigFile) setSource(path string) { c.source = path }

// Save writes the config back to the file it was loaded from, see the README. Fails with ErrNoSource if it wasn't
// loaded from a file.
func (c *DoupRepoConfigFile) Save() error { return save(c, c.source) }

// ToFile writes the config to path, as JSON or YAML depending on its extension.
func (c *DoupRepoConfigFile) ToFile(path string) error { return toFile(c, path) }

// ToJSON serializes the config as JSON.
func (c *DoupRepoConfigFile) ToJSON() ([]byte, error) { return toJSON(c) }

// ToYAML serializes the config as YAML.
func (c *DoupRepoConfigFile) ToYAML() ([]byte, error) { return toYAML(c) }

// LockPath is where this config's lock file lives: next to the config file. Empty when the config was not loaded
// from a file.
func (c *DoupRepoConfigFile) LockPath() string {
	if c.source == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(c.source), LockFileName)
}

// Plugins returns the platform followed by every ecosystem, in config order.
func (c *DoupRepoConfigFile) Plugins() []*DoupRepoPlugin {
	plugins := make([]*DoupRepoPlugin, 0, len(c.Ecosystems)+1)
	plugins = append(plugins, &c.Platform)
	for i := range c.Ecosystems {
		plugins = append(plugins, &c.Ecosystems[i])
	}
	return plugins
}

// pointers returns the JSON pointer of every plugin, matching Plugins.
func (c *DoupRepoConfigFile) pointers() []string {
	pointers := []string{"/platform"}
	for i := range c.Ecosystems {
		pointers = append(pointers, "/ecosystems/"+strconv.Itoa(i))
	}
	return pointers
}

// hydrate parses every plugin's `use` (& checks any script), checks plugin ids, every `${secret:...}` reference is
// well formed & every network rule is valid.
func (c *DoupRepoConfigFile) hydrate(baseDir string, view View) error {
	if err := checkSecretRefs(c.With, "/with"); err != nil {
		return err
	}
	pointers := c.pointers()
	scripts := scriptResolver{baseDir: baseDir}
	for i, plugin := range c.Plugins() {
		role := RoleEcosystem
		if i == 0 {
			role = RolePlatform
		}
		ref, err := ParsePluginRef(plugin.Use, role)
		if err != nil {
			return err
		}
		if ref.Script != nil {
			if ref.Script.Path, err = scripts.resolve(plugin.Use); err != nil {
				return err
			}
		}
		plugin.ref, plugin.role = ref, role

		if err := checkSecretRefs(plugin.With, pointers[i]+"/with"); err != nil {
			return err
		}
		if plugin.Network != nil && !plugin.Network.Disabled {
			if err := checkRules(plugin.Network.Allow, pointers[i]+"/network/allow", view); err != nil {
				return err
			}
			if err := checkRules(plugin.Network.Deny, pointers[i]+"/network/deny", view); err != nil {
				return err
			}
		}
	}
	if err := c.checkPluginNames(); err != nil {
		return err
	}
	return c.checkRuleEcosystems()
}

// checkRuleEcosystems checks every ecosystem a dependency rule names is one of the config's ecosystem plugins, or the
// ecosystem doup adds itself.
func (c *DoupRepoConfigFile) checkRuleEcosystems() error {
	known := map[string]bool{ImplicitEcosystemName: true}
	for i := range c.Ecosystems {
		known[c.Ecosystems[i].Name()] = true
	}
	for i, rule := range c.DependencyRules {
		if rule.Match == nil {
			continue
		}
		for _, name := range rule.Match.Ecosystems {
			if !known[name] {
				return &UnknownRuleEcosystemError{Rule: i, Name: name}
			}
		}
	}
	return nil
}

// checkPluginNames checks no two plugins have the same name, whether it comes from an `id` or is derived from `use`.
func (c *DoupRepoConfigFile) checkPluginNames() error {
	plugins, pointers := c.Plugins(), c.pointers()
	for i, plugin := range plugins {
		for j := i + 1; j < len(plugins); j++ {
			if other := plugins[j]; other.Name() == plugin.Name() {
				return &DuplicatePluginNameError{
					Name: plugin.Name(), First: pointers[i], Second: pointers[j],
					withoutID: plugin.ID == "" || other.ID == "",
				}
			}
		}
	}
	return nil
}

// applyDefaults fills in the pull request limits left out, & merges the top-level With into every plugin's With, key
// by key: a plugin's own key wins.
func (c *DoupRepoConfigFile) applyDefaults() {
	c.PullRequests = c.PullRequests.withDefaults()
	if len(c.With) == 0 {
		return
	}
	for _, plugin := range c.Plugins() {
		with, _ := cloneValue(c.With).(map[string]any)
		for key, value := range plugin.With {
			with[key] = value
		}
		plugin.With = with
	}
}

// checkBot checks every `${secret:NAME}` in a plugin's With is one of the bot config's secrets, & that a plugin with
// `network: false` references none.
func (c *DoupRepoConfigFile) checkBot(bot *DoupBotConfigFile) error {
	pointers := c.pointers()
	for i, plugin := range c.Plugins() {
		first := ""
		_, err := replaceSecretRefs(cloneValue(plugin.With), pointers[i]+"/with",
			func(name, pointer string) (string, error) {
				if _, ok := bot.Secrets[name]; !ok {
					return "", &UnknownSecretError{Name: name, Plugin: plugin.Name(), Pointer: pointer}
				}
				if first == "" {
					first = pointer
				}
				return "", nil
			})
		if err != nil {
			return err
		}
		if first != "" && plugin.Network != nil && plugin.Network.Disabled {
			return &SecretsNeedNetworkError{Plugin: plugin.Name(), Pointer: first}
		}
	}
	return nil
}

// RepoEnvPrefix is the env prefix scoping overrides to the bot's repo at index, eg: `DOUP_REPO_0`, see WithEnvScope.
func RepoEnvPrefix(index int) string {
	return RepoEnvPrefixBase + "_" + strconv.Itoa(index)
}

// DoupRepoPlugin is a plugin doup runs against a repo.
type DoupRepoPlugin struct {
	// ID names the plugin when set, like a GitHub Actions step's `id`. It is optional & must be unique in the config,
	// see Name. Useful to tell apart the same plugin used more than once.
	ID string `json:"id,omitzero"`

	// Use says which plugin to run, see ParsePluginRef & Reference.
	Use string `json:"use"`

	// With is the plugin's settings, handed to it as is, which validates them itself. Once loaded, the schema
	// guarantees every key is snake_case (`[a-z][a-z0-9_]*`) & every value a string, a number (float64) or a bool,
	// never nil, a map or a slice, so each setting can become one env var. Its strings may reference the bot config's
	// secrets as `${secret:NAME}`, which the plugin only ever sees as a placeholder, see ReplaceSecretRefs.
	With map[string]any `json:"with,omitzero"`

	// Network is where the plugin may reach on the network, nil being the default: every public destination.
	Network *PluginNetwork `json:"network,omitzero"`

	// ref is Use parsed when the config was loaded, for a script it holds the resolved path. role is where the plugin
	// sat in the config. Both are only used while Use is still what was parsed.
	ref  PluginRef
	role PluginRole
}

// Reference is what Use refers to. For a script plugin of a loaded config, its path is absolute & resolved. If Use
// was changed after loading (or the plugin was never loaded) it is parsed again, as an ecosystem plugin unless it
// was the platform, so a script is not resolved & a reference that is not valid gives a zero PluginRef.
func (p *DoupRepoPlugin) Reference() PluginRef {
	if p.ref.Use != "" && p.ref.Use == p.Use {
		return p.ref
	}
	role := p.role
	if role == "" {
		role = RoleEcosystem
	}
	ref, err := ParsePluginRef(p.Use, role)
	if err != nil {
		return PluginRef{}
	}
	return ref
}

// Name is a short name that doesn't change with the plugin's version: its `id` when it has one, otherwise a name
// derived from Use, see PluginRef.Name.
func (p *DoupRepoPlugin) Name() string {
	if p.ID != "" {
		return p.ID
	}
	return p.Reference().Name()
}

// scriptResolver finds the script plugins of a config, which must be inside the repository.
type scriptResolver struct {
	baseDir string

	base, root string
	ready      bool
}

// resolve returns the absolute path of the script, with symlinks resolved. The script is looked for from the dir of
// the config & must be a regular file inside the repository, whose root is the nearest dir with a `.git` (a dir or a
// file) at or above the config's, or the config's dir when there is none. Its extension has been checked already.
func (r *scriptResolver) resolve(use string) (string, error) {
	if !r.ready {
		base, err := filepath.Abs(r.baseDir)
		if err != nil {
			return "", err
		}
		r.base, r.root, r.ready = base, repoRoot(base), true
	}
	path := filepath.Join(r.base, filepath.FromSlash(use))
	if !within(r.root, path) {
		return "", &ScriptOutsideRepoError{Use: use}
	}

	target, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", &ScriptNotFoundError{Use: use, Path: path}
	}
	if err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(r.root)
	if err != nil {
		return "", err
	}
	if !within(realRoot, target) {
		return "", &ScriptOutsideRepoError{Use: use}
	}
	if info, err := os.Stat(target); err != nil || !info.Mode().IsRegular() {
		return "", &ScriptNotFoundError{Use: use, Path: path}
	}
	return target, nil
}

// ResolveScript finds the script plugin use (eg: `./tools/apm.ts`) as a repo config in configDir would: its absolute
// path with symlinks resolved, or the error loading the config would give when it is missing, not a regular file or
// outside the repository. Its extension is not checked, parse use with ParsePluginRef for that.
func ResolveScript(configDir, use string) (string, error) {
	resolver := scriptResolver{baseDir: configDir}
	return resolver.resolve(use)
}

// repoRoot is the nearest dir at or above dir that has a `.git`, dir itself when there is none.
func repoRoot(dir string) string {
	for current := dir; ; {
		if _, err := os.Stat(filepath.Join(current, ".git")); err == nil {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			return dir
		}
		current = parent
	}
}

// within reports whether path is root or something inside it.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// The pull request limits' defaults, used when a repo config leaves a limit out.
const (
	// DefaultMaxOpen is the default PullRequestLimits.MaxOpen.
	DefaultMaxOpen = 10
	// DefaultMaxNewPerHour is the default PullRequestLimits.MaxNewPerHour: no limit.
	DefaultMaxNewPerHour = 0
)

// PullRequestLimits limits how many new pull requests doup opens in a repo, see the schema. A nil limit was left out of
// the config: in ViewResolved it is filled in with its default, while ViewLiteral keeps it nil so saving never writes
// a default into the file. Read the limits through MaxOpen & MaxNewPerHour, which give the default for a nil. A
// limit of 0 is off.
type PullRequestLimits struct {
	// MaxOpenLimit is `max_open`: the most pull requests from doup's branches open at once.
	MaxOpenLimit *int `json:"max_open,omitzero"`
	// MaxNewPerHourLimit is `max_new_per_hour`: the most new pull requests in each UTC clock hour.
	MaxNewPerHourLimit *int `json:"max_new_per_hour,omitzero"`
}

// MaxOpen is the most pull requests from doup's branches that may be open at once, 0 for no limit.
func (l PullRequestLimits) MaxOpen() int { return valueOr(l.MaxOpenLimit, DefaultMaxOpen) }

// MaxNewPerHour is the most new pull requests doup may open in each UTC clock hour, 0 for no limit.
func (l PullRequestLimits) MaxNewPerHour() int {
	return valueOr(l.MaxNewPerHourLimit, DefaultMaxNewPerHour)
}

// IsZero reports whether both limits were left out, so `pull_requests` is left out when saving.
func (l PullRequestLimits) IsZero() bool { return l.MaxOpenLimit == nil && l.MaxNewPerHourLimit == nil }

func (l PullRequestLimits) withDefaults() PullRequestLimits {
	maxOpen, maxNew := l.MaxOpen(), l.MaxNewPerHour()
	return PullRequestLimits{MaxOpenLimit: &maxOpen, MaxNewPerHourLimit: &maxNew}
}

func valueOr(value *int, def int) int {
	if value == nil {
		return def
	}
	return *value
}
