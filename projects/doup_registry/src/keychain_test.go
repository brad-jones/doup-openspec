package src

import (
	"context"
	"errors"
	"testing"

	dockerconfig "github.com/docker/go-sdk/config"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	dockerregistry "github.com/moby/moby/api/types/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// keysOver is a keychain over config (or loadErr), logging into the returned buffer, with no helper installed.
func keysOver(config dockerconfig.Config, loadErr error) (*keychain, *syncBuffer) {
	logger, logs := debugLogger()
	keys := newKeychain(logger)
	keys.load = func() (dockerconfig.Config, error) { return config, loadErr }
	keys.lookPath = func(string) (string, error) { return "", errors.New("not found") }
	return keys, logs
}

func resolve(t *testing.T, keys *keychain, registry string) *authn.AuthConfig {
	t.Helper()
	reg, err := name.NewRegistry(registry)
	require.NoError(t, err)
	authenticator, err := keys.ResolveContext(context.Background(), reg)
	require.NoError(t, err)
	config, err := authenticator.Authorization()
	require.NoError(t, err)
	return config
}

func TestKeychainNoDockerConfig(t *testing.T) {
	keys, logs := keysOver(dockerconfig.Config{}, errors.Join(errors.New("missing"), dockerconfig.ErrConfigFileNotFound))
	assert.Equal(t, &authn.AuthConfig{}, resolve(t, keys, "ghcr.io"))
	assert.Empty(t, logs.String(), "silently anonymous")
}

func TestKeychainNoCredentials(t *testing.T) {
	keys, logs := keysOver(dockerconfig.Config{}, nil)
	assert.Equal(t, &authn.AuthConfig{}, resolve(t, keys, "ghcr.io"))
	assert.Empty(t, logs.String(), "silently anonymous")
}

func TestKeychainUnreadableConfig(t *testing.T) {
	keys, logs := keysOver(dockerconfig.Config{}, errors.New("load config: unexpected end of JSON input"))
	assert.Equal(t, &authn.AuthConfig{}, resolve(t, keys, "ghcr.io"))
	assert.Equal(t, &authn.AuthConfig{}, resolve(t, keys, "ghcr.io"))

	logged := records(t, logs)
	require.Len(t, logged, 1, "warned once per registry")
	assert.Equal(t, "WARN", logged[0]["level"])
	assert.Equal(t, "ghcr.io", logged[0]["registry"])
	assert.Contains(t, logged[0]["msg"], "failed to read the docker config")
	assert.Contains(t, logged[0]["error"], "unexpected end of JSON input")
}

func TestKeychainFailingLookup(t *testing.T) {
	// An `auth` that isn't base64 fails go-sdk's lookup. Its value must not reach the log.
	keys, logs := keysOver(dockerconfig.Config{AuthConfigs: map[string]dockerregistry.AuthConfig{
		"ghcr.io": {Auth: "not base64 s3cr3t!"},
	}}, nil)
	assert.Equal(t, &authn.AuthConfig{}, resolve(t, keys, "ghcr.io"))

	logged := records(t, logs)
	require.Len(t, logged, 1)
	assert.Equal(t, "WARN", logged[0]["level"])
	assert.Equal(t, "ghcr.io", logged[0]["registry"])
	assert.Contains(t, logged[0]["msg"], "using the registry anonymously")
	assert.NotContains(t, logs.String(), "s3cr3t")
}

func TestKeychainHelperNotInstalled(t *testing.T) {
	keys, logs := keysOver(dockerconfig.Config{CredentialHelpers: map[string]string{
		"ghcr.io": "doup-test-missing-helper",
	}}, nil)
	assert.Equal(t, &authn.AuthConfig{}, resolve(t, keys, "ghcr.io"))

	logged := records(t, logs)
	require.Len(t, logged, 1)
	assert.Contains(t, logged[0]["msg"], "credential helper isn't installed")
	assert.Equal(t, "doup-test-missing-helper", logged[0]["helper"])
}

func TestKeychainFound(t *testing.T) {
	keys, logs := keysOver(dockerconfig.Config{AuthConfigs: map[string]dockerregistry.AuthConfig{
		"ghcr.io":         {Username: "user", Password: "pass"},
		"registry.acme.x": {IdentityToken: "identity"},
		"quay.io":         {Auth: "dXNlcjpwYXNz"}, // user:pass
	}}, nil)
	assert.Equal(t, &authn.AuthConfig{Username: "user", Password: "pass"}, resolve(t, keys, "ghcr.io"))
	identity := resolve(t, keys, "registry.acme.x")
	assert.Equal(t, "identity", identity.IdentityToken)
	fromAuth := resolve(t, keys, "quay.io")
	assert.Equal(t, "user", fromAuth.Username)
	assert.Equal(t, "pass", fromAuth.Password)
	assert.Empty(t, logs.String())
}

func TestKeychainDockerHubLegacyName(t *testing.T) {
	keys, _ := keysOver(dockerconfig.Config{AuthConfigs: map[string]dockerregistry.AuthConfig{
		"https://index.docker.io/v1/": {Username: "hub", Password: "pass"},
	}}, nil)
	repo, err := parseRepository("docker.io/acme/private")
	require.NoError(t, err)

	authenticator, err := keys.ResolveContext(context.Background(), repo)
	require.NoError(t, err)
	config, err := authenticator.Authorization()
	require.NoError(t, err)
	assert.Equal(t, "hub", config.Username)
	assert.Equal(t, "pass", config.Password)
}

func TestKeychainLoadsOnce(t *testing.T) {
	loads := 0
	keys := newKeychain(nil)
	keys.load = func() (dockerconfig.Config, error) {
		loads++
		return dockerconfig.Config{}, nil
	}
	resolve(t, keys, "ghcr.io")
	resolve(t, keys, "quay.io")
	assert.Equal(t, 1, loads)
}
