package src

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"maps"
	"slices"
)

// redacted is what a secret's value is shown as when it is printed or logged.
const redacted = "<redacted>"

// SecretValue is the value of a static secret. It prints & logs as `<redacted>`, so a secret never leaks through
// `fmt` (`%v`, `%+v` or `%#v`) or `log/slog`, wherever it is held. Converting it to a string gets the real value.
// JSON & YAML still hold the real value, so a config round trips.
type SecretValue string

func (SecretValue) String() string { return redacted }

func (SecretValue) GoString() string { return redacted }

func (SecretValue) LogValue() slog.Value { return slog.StringValue(redacted) }

// BotSecret is a secret that plugins may use but never see. A repo's config references it in a plugin's `with` as
// `${secret:NAME}`, the plugin only ever sees a placeholder that is swapped for the real value in the headers of
// requests to Hosts. The bot config gives the hosts, so anyone who can commit to a repo can't send it anywhere else.
// Exactly one of Value or OIDC is set.
type BotSecret struct {
	// Value is the secret itself.
	Value SecretValue `json:"value,omitzero"`

	// OIDC is how to mint the secret with an OIDC ID token instead.
	OIDC *OIDCCredential `json:"oidc,omitzero"`

	// Hosts are the only destinations the secret is ever sent to, as network rules.
	Hosts []string `json:"hosts"`
}

// BotSecrets are the bot config's secrets by name. It logs as a group of its secrets without their values.
type BotSecrets map[string]BotSecret

// LogValue shows each secret without its value, see BotSecret.LogValue.
func (s BotSecrets) LogValue() slog.Value {
	attrs := make([]slog.Attr, 0, len(s))
	for _, name := range slices.Sorted(maps.Keys(s)) {
		attrs = append(attrs, slog.Any(name, s[name]))
	}
	return slog.GroupValue(attrs...)
}

// IsOIDC reports whether the secret is minted with OIDC.
func (s BotSecret) IsOIDC() bool { return s.OIDC != nil }

// LogValue shows the secret without its value.
func (s BotSecret) LogValue() slog.Value {
	attrs := []slog.Attr{slog.Any("hosts", s.Hosts)}
	if s.OIDC != nil {
		return slog.GroupValue(append(attrs, slog.String("oidc", string(s.OIDC.Provider())))...)
	}
	return slog.GroupValue(append(attrs, slog.String("value", redacted))...)
}

// OIDCProvider names a provider a credential can be minted from, see OIDCCredential.
type OIDCProvider string

const (
	OIDCProviderAzure      OIDCProvider = "azure"
	OIDCProviderJfrog      OIDCProvider = "jfrog"
	OIDCProviderAWS        OIDCProvider = "aws"
	OIDCProviderCloudsmith OIDCProvider = "cloudsmith"
	OIDCProviderGCP        OIDCProvider = "gcp"
)

// OIDCCredential is how a short lived credential is minted from an OIDC ID token, with the same providers as
// Dependabot's proxy. Exactly one provider is set. As JSON it is an object tagged by `provider`, eg:
// `{"provider": "azure", "tenant_id": "t", "client_id": "c"}`. Config only describes it, minting is up to the proxy.
type OIDCCredential struct {
	Azure      *OIDCAzure
	Jfrog      *OIDCJfrog
	AWS        *OIDCAWS
	Cloudsmith *OIDCCloudsmith
	GCP        *OIDCGCP
}

// OIDCAzure is an Azure DevOps access token, via Entra ID workload identity federation.
type OIDCAzure struct {
	TenantID string `json:"tenant_id"`
	ClientID string `json:"client_id"`
}

// OIDCJfrog is a JFrog Platform access token.
type OIDCJfrog struct {
	// URL is the JFrog Platform, eg: `https://acme.jfrog.io`.
	URL                 string `json:"url"`
	ProviderName        string `json:"provider_name"`
	Audience            string `json:"audience,omitzero"`
	IdentityMappingName string `json:"identity_mapping_name,omitzero"`
}

// OIDCAWS is an AWS CodeArtifact authorization token, via `AssumeRoleWithWebIdentity`.
type OIDCAWS struct {
	Region      string `json:"region"`
	AccountID   string `json:"account_id"`
	RoleName    string `json:"role_name"`
	Domain      string `json:"domain"`
	DomainOwner string `json:"domain_owner"`
	// Audience defaults to `sts.amazonaws.com`.
	Audience string `json:"audience,omitzero"`
}

// OIDCCloudsmith is a Cloudsmith API token.
type OIDCCloudsmith struct {
	Namespace   string `json:"namespace"`
	ServiceSlug string `json:"service_slug"`
	Audience    string `json:"audience"`
	// APIHost defaults to `api.cloudsmith.io`.
	APIHost string `json:"api_host,omitzero"`
}

// OIDCGCP is a Google Cloud access token, via workload identity federation.
type OIDCGCP struct {
	// WorkloadIdentityProvider eg: `projects/123/locations/global/workloadIdentityPools/my-pool/providers/my-provider`.
	WorkloadIdentityProvider string `json:"workload_identity_provider"`
	// ServiceAccount to impersonate, empty to use the federated token directly.
	ServiceAccount string `json:"service_account,omitzero"`
	// Audience defaults to `//iam.googleapis.com/<workload_identity_provider>`.
	Audience string `json:"audience,omitzero"`
}

// Provider returns the provider that is set, empty when none is.
func (c OIDCCredential) Provider() OIDCProvider {
	switch {
	case c.Azure != nil:
		return OIDCProviderAzure
	case c.Jfrog != nil:
		return OIDCProviderJfrog
	case c.AWS != nil:
		return OIDCProviderAWS
	case c.Cloudsmith != nil:
		return OIDCProviderCloudsmith
	case c.GCP != nil:
		return OIDCProviderGCP
	}
	return ""
}

func (c OIDCCredential) MarshalJSON() ([]byte, error) {
	switch provider := c.Provider(); provider {
	case OIDCProviderAzure:
		return marshalTagged(provider, c.Azure)
	case OIDCProviderJfrog:
		return marshalTagged(provider, c.Jfrog)
	case OIDCProviderAWS:
		return marshalTagged(provider, c.AWS)
	case OIDCProviderCloudsmith:
		return marshalTagged(provider, c.Cloudsmith)
	case OIDCProviderGCP:
		return marshalTagged(provider, c.GCP)
	}
	return nil, fmt.Errorf("oidc credential has no provider")
}

// UnmarshalJSON rejects unknown members, so a typo never silently drops a setting.
func (c *OIDCCredential) UnmarshalJSON(data []byte) error {
	var probe struct {
		Provider OIDCProvider `json:"provider"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return err
	}
	*c = OIDCCredential{}
	switch probe.Provider {
	case OIDCProviderAzure:
		return unmarshalTagged(data, &c.Azure)
	case OIDCProviderJfrog:
		return unmarshalTagged(data, &c.Jfrog)
	case OIDCProviderAWS:
		return unmarshalTagged(data, &c.AWS)
	case OIDCProviderCloudsmith:
		return unmarshalTagged(data, &c.Cloudsmith)
	case OIDCProviderGCP:
		return unmarshalTagged(data, &c.GCP)
	}
	return fmt.Errorf("unknown oidc provider %q", probe.Provider)
}

type tagged[T any] struct {
	Provider OIDCProvider `json:"provider"`
	Fields   *T           `json:",embed"`
}

func marshalTagged[T any](provider OIDCProvider, fields *T) ([]byte, error) {
	return json.Marshal(tagged[T]{Provider: provider, Fields: fields})
}

func unmarshalTagged[T any](data []byte, out **T) error {
	in := tagged[T]{Fields: new(T)}
	if err := json.Unmarshal(data, &in, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	*out = in.Fields
	return nil
}

const (
	// DefaultCacheMaxSize is the most the proxy's response cache holds by default: 1 GiB.
	DefaultCacheMaxSize uint64 = 1 << 30

	// DefaultCacheMaxEntrySize is the size above which a response isn't cached by default: 100 MiB.
	DefaultCacheMaxEntrySize uint64 = 100 << 20
)

// ProxyCache is whether the proxy keeps a response cache, & how big. The zero value is on, with the default limits.
// Written as `true`/`false` or as its limits in bytes, eg: `{max_size: 1073741824}`.
type ProxyCache struct {
	Off bool

	// MaxSize & MaxEntrySize are 0 for their defaults, see Limits.
	MaxSize      uint64
	MaxEntrySize uint64
}

// Limits returns the cache's limits in bytes, with the defaults filled in. on is false when the cache is off. It
// doesn't know whether the proxy is disabled, see ProxyConfig.CacheLimits for that.
func (c ProxyCache) Limits() (maxSize, maxEntrySize uint64, on bool) {
	if c.Off {
		return 0, 0, false
	}
	maxSize, maxEntrySize = DefaultCacheMaxSize, DefaultCacheMaxEntrySize
	if c.MaxSize != 0 {
		maxSize = c.MaxSize
	}
	if c.MaxEntrySize != 0 {
		maxEntrySize = c.MaxEntrySize
	}
	return maxSize, maxEntrySize, true
}

// IsZero reports whether the cache is on with the default limits, so it can be left out.
func (c ProxyCache) IsZero() bool {
	maxSize, maxEntrySize, on := c.Limits()
	return on && maxSize == DefaultCacheMaxSize && maxEntrySize == DefaultCacheMaxEntrySize
}

func (c ProxyCache) MarshalJSON() ([]byte, error) {
	maxSize, maxEntrySize, on := c.Limits()
	if !on {
		return []byte("false"), nil
	}
	return json.Marshal(struct {
		MaxSize      uint64 `json:"max_size"`
		MaxEntrySize uint64 `json:"max_entry_size"`
	}{maxSize, maxEntrySize})
}

func (c *ProxyCache) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if dec.PeekKind() != '{' {
		var enabled bool
		if err := json.UnmarshalDecode(dec, &enabled); err != nil {
			return err
		}
		*c = ProxyCache{Off: !enabled}
		return nil
	}
	var limits struct {
		MaxSize      uint64 `json:"max_size"`
		MaxEntrySize uint64 `json:"max_entry_size"`
	}
	if err := json.UnmarshalDecode(dec, &limits); err != nil {
		return err
	}
	*c = ProxyCache{MaxSize: limits.MaxSize, MaxEntrySize: limits.MaxEntrySize}
	return nil
}
