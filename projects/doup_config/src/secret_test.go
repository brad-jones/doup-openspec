package src

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const secretBot = `{
	"secrets": {
		"github_token": {"value": "s3cr3t-value", "hosts": ["api.github.com"]},
		"azure": {"oidc": {"provider": "azure", "tenant_id": "t", "client_id": "c"}, "hosts": ["dev.azure.com"]}
	},
	"repos": [{"origin": "https://github.com/a/b.git", "auth": {"user": "u", "pass": "p"}}]
}`

func TestSecretValuesAreNeverPrintedOrLogged(t *testing.T) {
	config := botFromJSON(t, []byte(secretBot))
	secret := config.Secrets["github_token"]
	require.Equal(t, SecretValue("s3cr3t-value"), secret.Value, "the real value is still there")

	for name, value := range map[string]any{
		"value":       secret.Value,
		"secret":      secret,
		"pointer":     &secret,
		"map":         config.Secrets,
		"config":      config,
		"config copy": *config,
	} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
			assert.NotContains(t, fmt.Sprintf(verb, value), "s3cr3t-value", "%s with %s", name, verb)
		}

		var out bytes.Buffer
		slog.New(slog.NewJSONHandler(&out, nil)).Info("loaded", "thing", value)
		assert.NotContains(t, out.String(), "s3cr3t-value", "%s logged as JSON", name)

		out.Reset()
		slog.New(slog.NewTextHandler(&out, nil)).Info("loaded", "thing", value)
		assert.NotContains(t, out.String(), "s3cr3t-value", "%s logged as text", name)
	}

	assert.Equal(t, "<redacted>", fmt.Sprintf("%v", secret.Value))
	assert.Equal(t, "<redacted>", fmt.Sprintf("%#v", secret.Value))
	assert.Equal(t, "s3cr3t-value", string(secret.Value), "converting gets the real value")
}

func TestLoggedConfigsNameWhatIsInThem(t *testing.T) {
	var out bytes.Buffer
	slog.New(slog.NewJSONHandler(&out, nil)).Info("loaded", "config", botFromJSON(t, []byte(secretBot)))
	log := out.String()
	assert.Contains(t, log, "github_token")
	assert.Contains(t, log, "api.github.com")
	assert.Contains(t, log, "azure")
	assert.Contains(t, log, "https://github.com/a/b.git")
	assert.NotContains(t, log, `"pass"`)
}

func TestSecretValuesStillRoundTrip(t *testing.T) {
	config := botFromJSON(t, []byte(secretBot))
	data, err := config.ToJSON()
	require.NoError(t, err)
	assert.Contains(t, string(data), "s3cr3t-value")
	roundTrips(t, config)

	assert.False(t, config.Secrets["github_token"].IsOIDC())
	assert.True(t, config.Secrets["azure"].IsOIDC())
	assert.Equal(t, &OIDCAzure{TenantID: "t", ClientID: "c"}, config.Secrets["azure"].OIDC.Azure)
}

func TestOIDCCredentialsNeedTheirProviderFields(t *testing.T) {
	secrets := func(oidc string) string {
		return `{"secrets": {"s": {"oidc": ` + oidc + `, "hosts": ["a.com"]}}, "repos": [{"origin": "https://a/b.git"}]}`
	}
	for _, oidc := range []string{
		`{"provider": "azure", "tenant_id": "t", "client_id": "c"}`,
		`{"provider": "jfrog", "url": "https://acme.jfrog.io", "provider_name": "github"}`,
		`{"provider": "aws", "region": "r", "account_id": "1", "role_name": "r", "domain": "d", "domain_owner": "o"}`,
		`{"provider": "cloudsmith", "namespace": "n", "service_slug": "s", "audience": "a"}`,
		`{"provider": "gcp", "workload_identity_provider": "projects/1"}`,
	} {
		config, err := FromJSON[DoupBotConfigFile]([]byte(secrets(oidc)))
		require.NoError(t, err, oidc)
		assert.True(t, config.Secrets["s"].IsOIDC(), oidc)
		roundTrips(t, config)
	}
	for _, oidc := range []string{
		`{"provider": "azure", "tenant_id": "t"}`,
		`{"provider": "jfrog", "url": "http://acme.jfrog.io", "provider_name": "github"}`,
		`{"provider": "gcp"}`,
		`{"provider": "nope"}`,
		`{"tenant_id": "t", "client_id": "c"}`,
		`{"provider": "azure", "tenant_id": "t", "client_id": "c", "extra": "x"}`,
	} {
		_, err := FromJSON[DoupBotConfigFile]([]byte(secrets(oidc)))
		var schemaErr *SchemaError
		assert.ErrorAs(t, err, &schemaErr, oidc)
	}
}

func TestSecretsNeedOneSourceAndHosts(t *testing.T) {
	for _, secret := range []string{
		`{"hosts": ["a.com"]}`,
		`{"value": "x"}`,
		`{"value": "x", "hosts": []}`,
		`{"value": "", "hosts": ["a.com"]}`,
		`{"value": "x", "oidc": {"provider": "gcp", "workload_identity_provider": "p"}, "hosts": ["a.com"]}`,
	} {
		assert.False(t, validBot(jsonValue(t,
			`{"secrets": {"s": `+secret+`}, "repos": [{"origin": "https://a/b.git"}]}`)), secret)
	}
}

func TestBotRejectsCamelCaseKeys(t *testing.T) {
	for _, key := range []string{`"repoEnv": []`, `"concurrency": {"pluginCalls": 2}`} {
		assert.False(t, validBot(jsonValue(t, `{`+key+`, "repos": [{"origin": "https://a/b.git"}]}`)), key)
	}
	assert.False(t, validBot(jsonValue(t,
		`{"repos": [{"origin": "git@a.com:a/b.git", "auth": {"keyPath": "./id"}}]}`)))
}

func TestInvalidNetworkRulesNameTheRuleAndWhereItIs(t *testing.T) {
	for _, tc := range []struct{ config, pointer string }{
		{`{"network": {"deny": ["exa mple.com"]}, "repos": [{"origin": "https://a/b.git"}]}`, "/network/deny/0"},
		{`{"network": {"allow": ["a.com", "exa mple.com"]}, "repos": [{"origin": "https://a/b.git"}]}`, "/network/allow/1"},
		{
			`{"secrets": {"s": {"value": "x", "hosts": ["exa mple.com"]}}, "repos": [{"origin": "https://a/b.git"}]}`,
			"/secrets/s/hosts/0",
		},
	} {
		_, err := FromJSON[DoupBotConfigFile]([]byte(tc.config))
		var invalid *InvalidNetworkRuleError
		require.ErrorAs(t, err, &invalid, tc.config)
		assert.Equal(t, tc.pointer, invalid.Pointer)
		assert.Contains(t, err.Error(), "exa mple.com")
		assert.Contains(t, err.Error(), tc.pointer)
	}
}

func TestNetworkRulesFromEnvReferencesAreOnlyCheckedOnceResolved(t *testing.T) {
	config := []byte(`{"secrets": {"s": {"value": "x", "hosts": ["${env:GHE_HOST}"]}},
		"repos": [{"origin": "https://a/b.git"}]}`)
	literal, err := FromJSON[DoupBotConfigFile](config)
	require.NoError(t, err)
	assert.Equal(t, []string{"${env:GHE_HOST}"}, literal.Secrets["s"].Hosts)

	value, err := parseJSON(config)
	require.NoError(t, err)
	merged, err := resolved[DoupBotConfigFile](
		cloneValue(value),
		"",
		options{env: environ{"GHE_HOST=ghe.example.com"}, envSet: true},
	)
	require.NoError(t, err)
	assert.Equal(t, []string{"ghe.example.com"}, merged.Secrets["s"].Hosts)

	_, err = resolved[DoupBotConfigFile](value, "", options{env: environ{"GHE_HOST=exa mple.com"}, envSet: true})
	var invalid *InvalidNetworkRuleError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "/secrets/s/hosts/0", invalid.Pointer)
}

func TestProxyCacheLimitsAreFilledIn(t *testing.T) {
	maxSize, maxEntrySize, on := ProxyCache{}.Limits()
	assert.True(t, on)
	assert.Equal(t, uint64(1<<30), maxSize)
	assert.Equal(t, uint64(100<<20), maxEntrySize)
	assert.True(t, ProxyCache{}.IsZero())

	maxSize, maxEntrySize, _ = ProxyCache{MaxSize: 1 << 20}.Limits()
	assert.Equal(t, uint64(1<<20), maxSize)
	assert.Equal(t, DefaultCacheMaxEntrySize, maxEntrySize)

	maxSize, maxEntrySize, _ = ProxyCache{MaxEntrySize: 5}.Limits()
	assert.Equal(t, DefaultCacheMaxSize, maxSize)
	assert.Equal(t, uint64(5), maxEntrySize)

	_, _, on = ProxyCache{Off: true}.Limits()
	assert.False(t, on)
	assert.False(t, ProxyCache{Off: true}.IsZero())
	assert.True(t, ProxyCache{MaxSize: DefaultCacheMaxSize}.IsZero())

	data, err := json.Marshal(ProxyCache{MaxSize: 1 << 20})
	require.NoError(t, err)
	assert.JSONEq(t, `{"max_size": 1048576, "max_entry_size": 104857600}`, string(data))
}

func TestProxyCacheIsOffWhenTheProxyIsDisabled(t *testing.T) {
	maxSize, _, on := ProxyConfig{Cache: ProxyCache{MaxSize: 1 << 20}}.CacheLimits()
	assert.True(t, on)
	assert.Equal(t, uint64(1<<20), maxSize)

	_, _, on = ProxyConfig{Disabled: true, Cache: ProxyCache{MaxSize: 1 << 20}}.CacheLimits()
	assert.False(t, on, "cache is ignored when the proxy is disabled")
}
