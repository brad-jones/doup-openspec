package src

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// sandboxKind is how a plugin reaches the network.
type sandboxKind int

const (
	// sandboxOffline has no route anywhere, for a plugin with `network: false`.
	sandboxOffline sandboxKind = iota
	// sandboxGateway reaches only the proxy, through a session of the plugin's own.
	sandboxGateway
	// sandboxDirect has a route of its own, for when the bot admin disabled the proxy.
	sandboxDirect
)

func (k sandboxKind) String() string {
	return [...]string{"offline", "gateway", "direct"}[k]
}

// CAPath is where a container finds the proxy's CA certificate.
const CAPath = "/etc/doup/ca.pem"

// proxyEnv points a container at the proxy & its CA, the Rust WIT's list. It is appended after any other env, so it
// wins.
func proxyEnv() []string {
	address := fmt.Sprintf("http://%s:%d", ProxyAlias, ProxyPort)
	env := []string{
		"HTTP_PROXY=" + address, "HTTPS_PROXY=" + address, "http_proxy=" + address, "https_proxy=" + address,
		"NO_PROXY=", "no_proxy=",
	}
	for _, name := range []string{
		"SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS", "CURL_CA_BUNDLE", "GIT_SSL_CAINFO", "REQUESTS_CA_BUNDLE",
	} {
		env = append(env, name+"="+CAPath)
	}
	return env
}

// networkPlan is how a plugin is put on the network, before anything is created.
type networkPlan struct {
	kind sandboxKind
	// secrets are the names of the bot secrets the plugin's config references.
	secrets []string
}

// planNetwork picks a plugin's sandbox kind & the secrets it references, per design D7. With the proxy disabled, a
// referenced OIDC secret is an *OIDCNeedsProxyError.
func planNetwork(spec PluginSpec, bot *doupconfig.DoupBotConfigFile) (networkPlan, error) {
	plan := networkPlan{secrets: doupconfig.SecretRefNames(spec.With)}
	for _, name := range plan.secrets {
		// Config checks references against the bot's secrets when it is loaded, so this is a caller's bug.
		if _, ok := bot.Secrets[name]; !ok {
			return plan, fmt.Errorf("doup host: plugin %q references the secret %q, which the bot config doesn't have",
				spec.Name, name)
		}
	}
	switch {
	case spec.Network != nil && spec.Network.Disabled:
		if len(plan.secrets) > 0 {
			return plan, fmt.Errorf("doup host: plugin %q has no network, so it can't use secrets", spec.Name)
		}
		plan.kind = sandboxOffline
	case bot.Proxy.Disabled:
		plan.kind = sandboxDirect
		for _, name := range plan.secrets {
			if bot.Secrets[name].OIDC != nil {
				return plan, &OIDCNeedsProxyError{Plugin: spec.Name, Secret: name}
			}
		}
	default:
		plan.kind = sandboxGateway
	}
	return plan, nil
}

// proxySecret maps a bot config secret onto the proxy's type, field for field (ADR-0018).
func proxySecret(name string, s doupconfig.BotSecret) doupproxy.Secret {
	hosts := slices.Clone(s.Hosts)
	if hosts == nil {
		hosts = []string{}
	}
	if s.OIDC == nil {
		return doupproxy.Secret{Value: &doupproxy.ValueSecret{Name: name, Hosts: hosts, Value: string(s.Value)}}
	}
	var c doupproxy.OIDCCredential
	switch o := s.OIDC; {
	case o.Azure != nil:
		c.Azure = &doupproxy.OIDCCredentialAzure{TenantID: o.Azure.TenantID, ClientID: o.Azure.ClientID}
	case o.Jfrog != nil:
		c.Jfrog = &doupproxy.OIDCCredentialJfrog{
			URL: o.Jfrog.URL, ProviderName: o.Jfrog.ProviderName,
			Audience: optional(o.Jfrog.Audience), IdentityMappingName: optional(o.Jfrog.IdentityMappingName),
		}
	case o.AWS != nil:
		c.Aws = &doupproxy.OIDCCredentialAws{
			Region: o.AWS.Region, AccountID: o.AWS.AccountID, RoleName: o.AWS.RoleName, Domain: o.AWS.Domain,
			DomainOwner: o.AWS.DomainOwner, Audience: optional(o.AWS.Audience),
		}
	case o.Cloudsmith != nil:
		c.Cloudsmith = &doupproxy.OIDCCredentialCloudsmith{
			Namespace: o.Cloudsmith.Namespace, ServiceSlug: o.Cloudsmith.ServiceSlug, Audience: o.Cloudsmith.Audience,
			APIHost: optional(o.Cloudsmith.APIHost),
		}
	case o.GCP != nil:
		c.Gcp = &doupproxy.OIDCCredentialGcp{
			WorkloadIdentityProvider: o.GCP.WorkloadIdentityProvider,
			ServiceAccount:           optional(o.GCP.ServiceAccount), Audience: optional(o.GCP.Audience),
		}
	}
	return doupproxy.Secret{Oidc: &doupproxy.OIDCSecret{Name: name, Hosts: hosts, Credential: c}}
}

// optional is nil for an empty string, which config uses for a setting left out.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// configEnv turns a plugin's config, its references already replaced, into env vars: each key upper-cased, a string
// as is, a number as its decimal digits & a boolean as `true` or `false`. Config guarantees snake_case keys & scalar
// values, so anything else is a caller's bug.
func configEnv(with map[string]any) ([]string, error) {
	env := make([]string, 0, len(with))
	for _, key := range slices.Sorted(maps.Keys(with)) {
		value, err := envValue(with[key])
		if err != nil {
			return nil, fmt.Errorf("doup host: the config's %q %w", key, err)
		}
		env = append(env, strings.ToUpper(key)+"="+value)
	}
	return env, nil
}

func envValue(v any) (string, error) {
	switch v := v.(type) {
	case string:
		return v, nil
	case bool:
		return strconv.FormatBool(v), nil
	case float64:
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return "", errors.New("is not a finite number")
		}
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	case float32:
		return envValue(float64(v))
	case int:
		return strconv.Itoa(v), nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case uint64:
		return strconv.FormatUint(v, 10), nil
	default:
		return "", fmt.Errorf("is a %T, not a string, number or boolean", v)
	}
}

// pluginNetwork is a loaded plugin's sandbox & session, & what its containers are given: its config as env vars, &
// the proxy's env & CA when it has a session.
type pluginNetwork struct {
	h         *Host
	kind      sandboxKind
	sandbox   *doupsandbox.Sandbox
	sessionID string
	// env is the plugin's config as env vars, held in memory only & never logged.
	env []string
	// proxyEnv & files point a container at the proxy & its CA, when the plugin has a session.
	proxyEnv []string
	files    []doupsandbox.File
	masker   *masker
	// runSandbox, when set, runs tools instead of the sandbox, for unit tests.
	runSandbox func(context.Context, doupsandbox.Spec) (*doupsandbox.Result, error)
}

// openNetwork gives a plugin its sandbox, & its session when it has one, & resolves its config, per design D7.
func (h *Host) openNetwork(ctx context.Context, spec PluginSpec) (_ *pluginNetwork, err error) {
	plan, err := planNetwork(spec, h.bot)
	if err != nil {
		return nil, err
	}
	n := &pluginNetwork{h: h, kind: plan.kind}
	defer func() {
		if err != nil {
			_ = n.close(context.WithoutCancel(ctx))
		}
	}()

	var proxy *proxyState
	sandboxSpec := doupsandbox.SandboxSpec{Direct: plan.kind == sandboxDirect}
	if plan.kind == sandboxGateway {
		if proxy, err = h.startedProxy(ctx, spec.ProxyImage); err != nil {
			return nil, err
		}
		sandboxSpec.Gateway = proxy.gateway
	}
	if n.sandbox, err = h.opts.Runtime.NewSandbox(ctx, sandboxSpec); err != nil {
		if proxy != nil && isDone(proxy.gateway.Done()) {
			// The proxy exited, so it couldn't join the sandbox.
			return nil, h.proxyGone(ctx, doupjsonrpc.ErrClosed)
		}
		return nil, fmt.Errorf("doup host: making plugin %q's sandbox: %w", spec.Name, err)
	}

	// Only the secrets the plugin's config references, & with the proxy on only their placeholders.
	values := map[string]string{}
	var secretValues []string
	for _, name := range plan.secrets {
		if v := string(h.bot.Secrets[name].Value); v != "" {
			secretValues = append(secretValues, v)
		}
	}
	n.masker = newMasker(secretValues)
	switch plan.kind {
	case sandboxGateway:
		if values, err = n.openSession(ctx, proxy, spec, plan.secrets); err != nil {
			return nil, err
		}
		n.proxyEnv = proxyEnv()
		n.files = []doupsandbox.File{{Path: CAPath, Content: proxy.caPEM, Mode: 0o644}}
	case sandboxDirect:
		for _, name := range plan.secrets {
			values[name] = string(h.bot.Secrets[name].Value)
		}
	}

	if n.env, err = resolveConfig(spec, values); err != nil {
		return nil, err
	}
	return n, nil
}

// resolveConfig replaces the secret references of a plugin's config with values (placeholders, or real values when
// direct), & turns it into env vars. spec.With is left unchanged.
func resolveConfig(spec PluginSpec, values map[string]string) ([]string, error) {
	with, err := doupconfig.ReplaceSecretRefs(map[string]any(spec.With), func(name string) (string, error) {
		v, ok := values[name]
		if !ok {
			return "", fmt.Errorf("doup host: plugin %q has no value for the secret %q", spec.Name, name)
		}
		return v, nil
	})
	if err != nil {
		return nil, err
	}
	withMap, _ := with.(map[string]any)
	return configEnv(withMap)
}

// sessionFor is a plugin's proxy session: on its sandbox's network, with its rules, its cache setting & only the
// secrets its config references.
func sessionFor(id string, network netip.Prefix, spec PluginSpec, bot *doupconfig.DoupBotConfigFile, names []string,
) doupproxy.Session {
	session := doupproxy.Session{
		ID: doupproxy.SessionID(id), Network: network.String(), Allow: doupproxy.Rules{}, Deny: doupproxy.Rules{},
		Cache: spec.Network.CacheEnabled(), Secrets: []doupproxy.Secret{},
	}
	if spec.Network != nil {
		session.Allow, session.Deny = rules(spec.Network.Allow), rules(spec.Network.Deny)
	}
	for _, name := range names {
		session.Secrets = append(session.Secrets, proxySecret(name, bot.Secrets[name]))
	}
	return session
}

// openSession admits the plugin to the proxy with its rules & referenced secrets, returning their placeholders.
func (n *pluginNetwork) openSession(ctx context.Context, proxy *proxyState, spec PluginSpec, names []string,
) (map[string]string, error) {
	prefix, ok := n.sandbox.GatewayNetwork()
	if !ok {
		return nil, fmt.Errorf("doup host: plugin %q's sandbox has no gateway network", spec.Name)
	}
	var suffix [4]byte
	_, _ = rand.Read(suffix[:])
	id := spec.Name + "-" + hex.EncodeToString(suffix[:])

	session := sessionFor(id, prefix, spec, n.h.bot, names)
	n.h.sessions.Store(id, spec.Name)
	n.sessionID = id
	opened, err := proxy.client.SessionsOpen(ctx, doupproxy.SessionsOpenParams{Session: session})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, n.h.proxyGone(ctx, fmt.Errorf("opening plugin %q's session: %w", spec.Name, err))
	}
	n.h.logger.Debug("opened a proxy session", slog.String("plugin", spec.Name), slog.String("session", id),
		slog.Any("secrets", names))
	return opened.Placeholders, nil
}

func isDone(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// close closes the plugin's session, then its sandbox, as doup_sandbox's README asks.
func (n *pluginNetwork) close(ctx context.Context) error {
	var errs []error
	if n.sessionID != "" {
		if client := n.h.proxy.client; client != nil {
			// The proxy may be gone, which closed the session anyway.
			_ = client.SessionsClose(ctx, doupproxy.SessionsCloseParams{ID: doupproxy.SessionID(n.sessionID)})
		}
		n.h.sessions.Delete(n.sessionID)
	}
	if n.sandbox != nil {
		errs = append(errs, n.sandbox.Close(ctx))
	}
	return errors.Join(errs...)
}
