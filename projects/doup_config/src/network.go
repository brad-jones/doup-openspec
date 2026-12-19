package src

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strconv"

	doupnetrule "github.com/brad-jones/doup-openspec/projects/doup_netrule"
)

// The network access the config describes: the bot config's `network` & `proxy`, & each plugin's `network`. Rules stay
// the strings written in the config & are checked on load with doupnetrule, whoever enforces them maps them onto
// its own types.

// BotNetwork is the network access shared by every plugin of every repo.
type BotNetwork struct {
	// Allow, when not empty, lists the only destinations any plugin may reach. On top of a plugin's own allow, which
	// can't widen it: a destination must match both.
	Allow []string `json:"allow,omitempty"`

	// Deny lists destinations no plugin may ever reach, added to the deny of every plugin.
	Deny []string `json:"deny,omitempty"`
}

// ProxyConfig is the proxy every plugin reaches the network through.
type ProxyConfig struct {
	// Disabled turns the proxy off completely: plugins get the real values of secrets & none of the network rules are
	// enforced.
	Disabled bool `json:"disabled,omitzero"`

	// Cache is the response cache shared by every plugin, on by default.
	Cache ProxyCache `json:"cache,omitzero"`

	// Image is the image of the proxy run beside the containers plugins run, see ParseProxyRef. Empty for the official
	// proxy image, `latest`. Unless pinned to a digest it runs as the repo's lock file pins it.
	Image string `json:"image,omitzero"`
}

// IsZero reports whether every setting is its default, so it can be left out.
func (p ProxyConfig) IsZero() bool {
	return !p.Disabled && p.Cache.IsZero() && p.Image == ""
}

// CacheLimits is the effective cache, see ProxyCache.Limits, except that it is off when the proxy is Disabled, as
// Cache is then ignored.
func (p ProxyConfig) CacheLimits() (maxSize, maxEntrySize uint64, on bool) {
	if p.Disabled {
		return 0, 0, false
	}
	return p.Cache.Limits()
}

// PluginNetwork is where a plugin, & every container it runs, may reach. A nil *PluginNetwork is the default: every
// public destination, with the cache on. Written as `false` (Disabled, no network at all), `true` (the default) or
// as its rules.
type PluginNetwork struct {
	Disabled bool

	// Allow, when not empty, lists the only destinations the plugin may reach, as far as the bot config's
	// `network.allow` lets.
	Allow []string

	// Deny always wins over Allow. The bot config's `network.deny` is always added to it.
	Deny []string

	// Cache is whether the plugin's requests may use the response cache, nil for the default: true.
	Cache *bool
}

// CacheEnabled reports whether the plugin's requests may use the response cache.
func (n *PluginNetwork) CacheEnabled() bool {
	return n == nil || n.Cache == nil || *n.Cache
}

type pluginNetworkRules struct {
	Allow []string `json:"allow,omitempty"`
	Deny  []string `json:"deny,omitempty"`
	Cache *bool    `json:"cache,omitzero"`
}

func (n PluginNetwork) MarshalJSON() ([]byte, error) {
	if n.Disabled {
		return []byte("false"), nil
	}
	return json.Marshal(pluginNetworkRules{Allow: n.Allow, Deny: n.Deny, Cache: n.Cache})
}

func (n *PluginNetwork) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if dec.PeekKind() != '{' {
		var enabled bool
		if err := json.UnmarshalDecode(dec, &enabled); err != nil {
			return err
		}
		*n = PluginNetwork{Disabled: !enabled}
		return nil
	}
	var rules pluginNetworkRules
	if err := json.UnmarshalDecode(dec, &rules); err != nil {
		return err
	}
	*n = PluginNetwork{Allow: rules.Allow, Deny: rules.Deny, Cache: rules.Cache}
	return nil
}

// checkRules checks every rule is valid, pointer being their JSON pointer. In ViewLiteral rules using `${env:...}`
// are skipped, as they're only known once resolved.
func checkRules(rules []string, pointer string, view View) error {
	for i, rule := range rules {
		if view == ViewLiteral && hasRefs(rule) {
			continue
		}
		if _, err := doupnetrule.ParseRule(rule); err != nil {
			return &InvalidNetworkRuleError{Pointer: pointer + "/" + strconv.Itoa(i), Err: err}
		}
	}
	return nil
}
