package src

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func secrets() doupconfig.BotSecrets {
	return doupconfig.BotSecrets{
		"github_token": {Value: "ghp_secret", Hosts: []string{"api.github.com"}},
		"npm_token":    {Value: "npm_secret", Hosts: []string{"registry.npmjs.org"}},
		"jfrog": {OIDC: &doupconfig.OIDCCredential{Jfrog: &doupconfig.OIDCJfrog{
			URL: "https://acme.jfrog.io", ProviderName: "github",
		}}, Hosts: []string{"acme.jfrog.io"}},
	}
}

// Every row of design D7's table.
func TestPlanNetwork(t *testing.T) {
	offline := &doupconfig.PluginNetwork{Disabled: true}
	rules := &doupconfig.PluginNetwork{Allow: []string{"registry.npmjs.org"}}
	cases := map[string]struct {
		network       *doupconfig.PluginNetwork
		proxyDisabled bool
		with          map[string]any
		want          sandboxKind
	}{
		"offline":                       {network: offline, want: sandboxOffline},
		"offline, proxy disabled":       {network: offline, proxyDisabled: true, want: sandboxOffline},
		"default network":               {want: sandboxGateway},
		"network rules":                 {network: rules, want: sandboxGateway},
		"default network, proxy off":    {proxyDisabled: true, want: sandboxDirect},
		"network rules, proxy disabled": {network: rules, proxyDisabled: true, want: sandboxDirect},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			bot := &doupconfig.DoupBotConfigFile{Secrets: secrets()}
			bot.Proxy.Disabled = tc.proxyDisabled
			plan, err := planNetwork(PluginSpec{Name: "p", Network: tc.network, With: tc.with}, bot)
			require.NoError(t, err)
			assert.Equal(t, tc.want, plan.kind)
		})
	}
}

// Scenario: OIDC without the proxy.
func TestPlanNetworkOIDCNeedsProxy(t *testing.T) {
	bot := &doupconfig.DoupBotConfigFile{Secrets: secrets()}
	bot.Proxy.Disabled = true
	_, err := planNetwork(PluginSpec{Name: "p", With: map[string]any{"token": "${secret:jfrog}"}}, bot)
	var oidc *OIDCNeedsProxyError
	require.ErrorAs(t, err, &oidc)
	assert.Equal(t, OIDCNeedsProxyError{Plugin: "p", Secret: "jfrog"}, *oidc)
	assert.Contains(t, err.Error(), "jfrog")

	bot.Proxy.Disabled = false
	_, err = planNetwork(PluginSpec{Name: "p", With: map[string]any{"token": "${secret:jfrog}"}}, bot)
	require.NoError(t, err)
}

// Scenario: Unreferenced secret.
func TestUnreferencedSecret(t *testing.T) {
	bot := &doupconfig.DoupBotConfigFile{Secrets: secrets()}
	spec := PluginSpec{Name: "p", With: map[string]any{"token": "${secret:github_token}", "n": 1.0}}
	plan, err := planNetwork(spec, bot)
	require.NoError(t, err)
	assert.Equal(t, []string{"github_token"}, plan.secrets)

	session := sessionFor("p-1", proxyNetwork, spec, bot, plan.secrets)
	require.Len(t, session.Secrets, 1)
	assert.Equal(t, "github_token", session.Secrets[0].Value.Name)
	assert.Equal(t, "10.99.0.1/24", session.Network)
	assert.True(t, session.Cache)
}

func TestSessionRulesAndCache(t *testing.T) {
	off := false
	spec := PluginSpec{Name: "p", Network: &doupconfig.PluginNetwork{
		Allow: []string{"registry.npmjs.org"}, Deny: []string{"evil.example"}, Cache: &off,
	}}
	session := sessionFor("p-1", proxyNetwork, spec, &doupconfig.DoupBotConfigFile{}, nil)
	assert.Equal(t, doupproxy.Rules{"registry.npmjs.org"}, session.Allow)
	assert.Equal(t, doupproxy.Rules{"evil.example"}, session.Deny)
	assert.False(t, session.Cache)
	b, err := json.Marshal(session)
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":"p-1","network":"10.99.0.1/24","allow":["registry.npmjs.org"],"deny":["evil.example"],
		"cache":false,"secrets":[]}`, string(b))
}

// The mapping of every secret kind onto the proxy's types.
func TestProxySecret(t *testing.T) {
	oidc := func(c doupconfig.OIDCCredential) doupconfig.BotSecret {
		return doupconfig.BotSecret{OIDC: &c, Hosts: []string{"h"}}
	}
	cases := map[string]struct {
		secret doupconfig.BotSecret
		want   string
	}{
		"value": {
			doupconfig.BotSecret{Value: "v", Hosts: []string{"h"}},
			`{"kind":"value","name":"s","hosts":["h"],"value":"v"}`,
		},
		"azure": {
			oidc(doupconfig.OIDCCredential{Azure: &doupconfig.OIDCAzure{TenantID: "t", ClientID: "c"}}),
			`{"kind":"oidc","name":"s","hosts":["h"],"credential":{"provider":"azure","tenantId":"t","clientId":"c"}}`,
		},
		"jfrog": {
			oidc(doupconfig.OIDCCredential{Jfrog: &doupconfig.OIDCJfrog{
				URL: "u", ProviderName: "p", Audience: "a", IdentityMappingName: "i",
			}}),
			`{"kind":"oidc","name":"s","hosts":["h"],"credential":{"provider":"jfrog","url":"u","providerName":"p",
				"audience":"a","identityMappingName":"i"}}`,
		},
		"aws": {
			oidc(doupconfig.OIDCCredential{AWS: &doupconfig.OIDCAWS{
				Region: "r", AccountID: "1", RoleName: "n", Domain: "d", DomainOwner: "o",
			}}),
			`{"kind":"oidc","name":"s","hosts":["h"],"credential":{"provider":"aws","region":"r","accountId":"1",
				"roleName":"n","domain":"d","domainOwner":"o"}}`,
		},
		"cloudsmith": {
			oidc(doupconfig.OIDCCredential{Cloudsmith: &doupconfig.OIDCCloudsmith{
				Namespace: "n", ServiceSlug: "s", Audience: "a", APIHost: "api",
			}}),
			`{"kind":"oidc","name":"s","hosts":["h"],"credential":{"provider":"cloudsmith","namespace":"n",
				"serviceSlug":"s","audience":"a","apiHost":"api"}}`,
		},
		"gcp": {
			oidc(doupconfig.OIDCCredential{GCP: &doupconfig.OIDCGCP{
				WorkloadIdentityProvider: "w", ServiceAccount: "sa",
			}}),
			`{"kind":"oidc","name":"s","hosts":["h"],"credential":{"provider":"gcp","workloadIdentityProvider":"w",
				"serviceAccount":"sa"}}`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			b, err := json.Marshal(proxySecret("s", tc.secret))
			require.NoError(t, err)
			assert.JSONEq(t, tc.want, string(b))
		})
	}
}

// Scenario: Env var names & values, & Placeholder in config & Escaped reference.
func TestResolveConfig(t *testing.T) {
	with := map[string]any{
		"repository": "acme/app", "retries": 3.0, "ratio": 0.5, "draft": true,
		"auth": "Bearer ${secret:github_token}", "note": "$${secret:x}",
	}
	env, err := resolveConfig(PluginSpec{Name: "p", With: with}, map[string]string{"github_token": "doup_placeholder"})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"AUTH=Bearer doup_placeholder", "DRAFT=true", "NOTE=${secret:x}", "RATIO=0.5", "REPOSITORY=acme/app",
		"RETRIES=3",
	}, env)
	assert.Equal(t, "Bearer ${secret:github_token}", with["auth"], "the caller's config is unchanged")
}

func TestResolveConfigRejectsNonScalars(t *testing.T) {
	_, err := resolveConfig(PluginSpec{Name: "p", With: map[string]any{"list": []any{"a"}}}, nil)
	require.Error(t, err)
}

func TestProxyEnv(t *testing.T) {
	assert.Equal(t, []string{
		"HTTP_PROXY=http://doup-proxy:3128", "HTTPS_PROXY=http://doup-proxy:3128",
		"http_proxy=http://doup-proxy:3128", "https_proxy=http://doup-proxy:3128", "NO_PROXY=", "no_proxy=",
		"SSL_CERT_FILE=/etc/doup/ca.pem", "NODE_EXTRA_CA_CERTS=/etc/doup/ca.pem", "CURL_CA_BUNDLE=/etc/doup/ca.pem",
		"GIT_SSL_CAINFO=/etc/doup/ca.pem", "REQUESTS_CA_BUNDLE=/etc/doup/ca.pem",
	}, proxyEnv())
}

// Proxy vars win over a `with` key such as `https_proxy`, as a later env entry wins.
func TestContainerEnvProxyWins(t *testing.T) {
	env, err := resolveConfig(PluginSpec{With: map[string]any{"https_proxy": "http://elsewhere:8080"}}, nil)
	require.NoError(t, err)
	got := containerEnv(&pluginNetwork{env: env, proxyEnv: proxyEnv()})
	last := map[string]string{}
	for _, kv := range got {
		k, v, _ := strings.Cut(kv, "=")
		last[k] = v
	}
	assert.Equal(t, "http://doup-proxy:3128", last["HTTPS_PROXY"])
	assert.Equal(t, "HTTPS_PROXY=http://elsewhere:8080", got[0], "the config comes first")
}

// Design D8's permissions: a private dir per host, holding dirs any user can use, removed on close.
func TestDirModes(t *testing.T) {
	_, err := New(t.Context(), Options{})
	require.Error(t, err, "a runtime is required")

	h, err := New(t.Context(), Options{Runtime: &doupsandbox.Runtime{}, TempDir: t.TempDir()})
	require.NoError(t, err)
	info, err := os.Stat(h.dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())

	dir, err := h.mkdirShared("init-")
	require.NoError(t, err)
	info, err = os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o777), info.Mode().Perm())

	require.NoError(t, h.Close(t.Context()))
	assert.NoDirExists(t, h.dir)
	_, err = h.LoadEcosystem(t.Context(), PluginSpec{Name: "p"})
	require.ErrorIs(t, err, ErrClosed)
}
