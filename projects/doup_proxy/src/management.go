package src

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupnetrule "github.com/brad-jones/doup-openspec/projects/doup_netrule"
	"github.com/brad-jones/doup-openspec/projects/doup_proxy/gen/management"
)

// exports implements the proxy's management interface, see proxy.openrpc.yaml.
type exports struct {
	proxy   *Proxy
	imports management.Imports
}

var _ management.Exports = (*exports)(nil)

func (e *exports) Initialize(_ context.Context, params management.InitializeParams) (management.InitializeResult,
	error,
) {
	var bad []string
	allow, allowProblems := parseRules("network.allow", params.Network.Allow)
	deny, denyProblems := parseRules("network.deny", params.Network.Deny)
	bad = append(append(bad, allowProblems...), denyProblems...)
	var cache *CacheLimits
	if params.Cache != nil {
		if params.Cache.MaxSize <= 0 || params.Cache.MaxEntrySize <= 0 {
			bad = append(bad, "cache: maxSize & maxEntrySize must be more than 0")
		}
		cache = &CacheLimits{MaxSize: uint64(params.Cache.MaxSize), MaxEntrySize: uint64(params.Cache.MaxEntrySize)}
	}
	if len(bad) > 0 {
		return management.InitializeResult{}, (&doupjsonrpc.Error{
			Code: doupjsonrpc.CodeInvalidParams, Message: "Invalid params: " + strings.Join(bad, "; "),
		}).WithData(problems(bad...))
	}
	ca, err := e.proxy.initialize(cache, BotRules{Allow: allow, Deny: deny})
	if err != nil {
		return management.InitializeResult{}, err
	}
	return management.InitializeResult{Version: Version, CaCertPem: ca.CertPEM()}, nil
}

func (e *exports) SessionsOpen(_ context.Context, params management.SessionsOpenParams) (management.OpenedSession,
	error,
) {
	if err := e.initialized(); err != nil {
		return management.OpenedSession{}, err
	}
	config, bad := e.sessionConfig(params.Session)
	if len(bad) > 0 {
		return management.OpenedSession{}, management.ErrInvalidSession.WithData(problems(bad...))
	}
	session, err := e.proxy.openSession(config)
	if err != nil {
		var conflict *ConflictError
		if errors.As(err, &conflict) {
			return management.OpenedSession{}, management.ErrSessionConflict.WithData(problems(conflict.Reason))
		}
		return management.OpenedSession{}, err
	}
	return management.OpenedSession{Placeholders: session.Placeholders()}, nil
}

func (e *exports) SessionsClose(_ context.Context, params management.SessionsCloseParams) error {
	if err := e.initialized(); err != nil {
		return err
	}
	e.proxy.registry.remove(string(params.ID))
	return nil
}

func (e *exports) CacheStats(context.Context) (management.CacheStats, error) {
	if err := e.initialized(); err != nil {
		return management.CacheStats{}, err
	}
	e.proxy.mu.Lock()
	cache := e.proxy.cache
	e.proxy.mu.Unlock()
	if cache == nil {
		return management.CacheStats{}, nil
	}
	stats := cache.Stats()
	return management.CacheStats{Enabled: true, Entries: int64(stats.Entries), Size: int64(stats.Size)}, nil
}

func (e *exports) CacheClear(context.Context) error {
	if err := e.initialized(); err != nil {
		return err
	}
	e.proxy.mu.Lock()
	cache := e.proxy.cache
	e.proxy.mu.Unlock()
	if cache == nil {
		return nil
	}
	return cache.Clear()
}

func (e *exports) initialized() error {
	e.proxy.mu.Lock()
	defer e.proxy.mu.Unlock()
	if !e.proxy.initialized {
		return management.ErrNotInitialized.WithData(problems("call initialize first"))
	}
	return nil
}

// sessionConfig validates a session, returning every problem with it. Problems never hold a secret's value.
func (e *exports) sessionConfig(session management.Session) (SessionConfig, []string) {
	var bad []string
	config := SessionConfig{ID: string(session.ID), Cache: session.Cache}
	if config.ID == "" {
		bad = append(bad, "id: must not be empty")
	}
	network, err := netip.ParsePrefix(session.Network)
	if err != nil {
		bad = append(bad, fmt.Sprintf("network: %q is not an address & prefix length, eg: 172.18.0.2/16",
			session.Network))
	} else if err := checkNetwork(network, e.proxy.options.Interfaces); err != nil {
		bad = append(bad, "network: "+err.Error())
	}
	config.Network = network
	var problems []string
	config.Allow, problems = parseRules("allow", session.Allow)
	bad = append(bad, problems...)
	config.Deny, problems = parseRules("deny", session.Deny)
	bad = append(bad, problems...)

	names := map[string]bool{}
	for i, secret := range session.Secrets {
		var name string
		var hosts []string
		out := SecretConfig{}
		switch {
		case secret.Value != nil:
			name, hosts = secret.Value.Name, secret.Value.Hosts
			out.Value = SecretValue(secret.Value.Value)
			if out.Value == "" {
				bad = append(bad, fmt.Sprintf("secrets[%d] (%s): value must not be empty", i, name))
			}
		case secret.Oidc != nil:
			name, hosts = secret.Oidc.Name, secret.Oidc.Hosts
			credential := secret.Oidc.Credential
			out.OIDC = &credential
			if providerOf(credential) == "" {
				bad = append(bad, fmt.Sprintf("secrets[%d] (%s): credential has no provider", i, name))
			}
		default:
			bad = append(bad, fmt.Sprintf("secrets[%d]: is neither a value nor an oidc secret", i))
			continue
		}
		out.Name = name
		switch {
		case name == "":
			bad = append(bad, fmt.Sprintf("secrets[%d]: name must not be empty", i))
		case names[name]:
			bad = append(bad, fmt.Sprintf("secrets[%d]: another secret is named %s", i, name))
		}
		names[name] = true
		if len(hosts) == 0 {
			bad = append(bad, fmt.Sprintf("secrets[%d] (%s): has no hosts, it would never be sent anywhere", i, name))
		}
		out.Hosts, problems = parseRules(fmt.Sprintf("secrets[%d] (%s).hosts", i, name), hosts)
		bad = append(bad, problems...)
		config.Secrets = append(config.Secrets, out)
	}
	return config, bad
}

// parseRules parses every rule, returning a problem naming each invalid one. Rules are never secret.
func parseRules(where string, entries []string) ([]Rule, []string) {
	var rules []Rule
	var bad []string
	for _, entry := range entries {
		rule, err := doupnetrule.ParseRule(entry)
		if err != nil {
			bad = append(bad, where+": "+err.Error())
			continue
		}
		rules = append(rules, rule)
	}
	return rules, bad
}
