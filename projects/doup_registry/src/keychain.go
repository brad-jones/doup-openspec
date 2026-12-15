package src

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"sync"

	dockerconfig "github.com/docker/go-sdk/config"
	dockerauth "github.com/docker/go-sdk/config/auth"
	"github.com/google/go-containerregistry/pkg/authn"
)

// keychain finds a registry's credentials in the docker config, through the same library & lookups `doup_sandbox`
// pulls images with, so whatever doup locks the runtime can pull. Anything that can't give credentials means anonymous.
type keychain struct {
	logger   *slog.Logger
	load     func() (dockerconfig.Config, error)
	lookPath func(string) (string, error)

	once    sync.Once
	config  *dockerconfig.Config
	loadErr error

	mu     sync.Mutex
	warned map[string]bool
}

var (
	_ authn.Keychain        = (*keychain)(nil)
	_ authn.ContextKeychain = (*keychain)(nil)
)

func newKeychain(logger *slog.Logger) *keychain {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &keychain{logger: logger, load: loadDockerConfig, lookPath: exec.LookPath, warned: map[string]bool{}}
}

// loadDockerConfig is go-sdk's Load, except that a `DOCKER_CONFIG` naming a dir that doesn't exist is no docker config,
// as it is to docker & as a missing `~/.docker` is to go-sdk, rather than an error.
func loadDockerConfig() (dockerconfig.Config, error) {
	config, err := dockerconfig.Load()
	if err != nil && os.Getenv("DOCKER_AUTH_CONFIG") == "" {
		if dir := os.Getenv(dockerconfig.EnvOverrideDir); dir != "" {
			if _, statErr := os.Stat(dir); errors.Is(statErr, fs.ErrNotExist) {
				return dockerconfig.Config{}, errors.Join(err, dockerconfig.ErrConfigFileNotFound)
			}
		}
	}
	return config, err
}

func (k *keychain) Resolve(resource authn.Resource) (authn.Authenticator, error) {
	return k.ResolveContext(context.Background(), resource)
}

// ResolveContext never fails: a registry without usable credentials is used anonymously.
func (k *keychain) ResolveContext(ctx context.Context, resource authn.Resource) (authn.Authenticator, error) {
	registry := resource.RegistryStr()
	k.once.Do(func() {
		config, err := k.load()
		switch {
		case errors.Is(err, dockerconfig.ErrConfigFileNotFound):
			k.config = &dockerconfig.Config{}
		case err != nil:
			k.loadErr = err
		default:
			k.config = &config
		}
	})
	if k.loadErr != nil {
		// go-sdk's load errors name the file & what is wrong with it, never a credential.
		k.warn(ctx, registry, "failed to read the docker config", slog.String("error", k.loadErr.Error()))
		return authn.Anonymous, nil
	}

	found, err := k.config.AuthConfigForHostname(registry)
	if err != nil {
		if !errors.Is(err, dockerconfig.ErrCredentialsNotFound) {
			// A credential helper's error holds its output, which may hold a secret, so only its type is logged.
			k.warn(ctx, registry, "failed to get the registry's credentials from the docker config",
				slog.String("helper", k.helper(registry)), slog.String("error_type", errorType(err)))
		}
		return authn.Anonymous, nil
	}

	credentials := authn.AuthConfig{
		Username:      found.Username,
		Password:      found.Password,
		Auth:          found.Auth,
		IdentityToken: found.IdentityToken,
		RegistryToken: found.RegistryToken,
	}
	if credentials == (authn.AuthConfig{}) {
		// go-sdk treats a credential helper that isn't installed as having no credentials, so it is warned about here.
		if helper := k.helper(registry); helper != "" {
			if _, err := k.lookPath("docker-credential-" + helper); err != nil {
				k.warn(ctx, registry, "the docker config's credential helper isn't installed",
					slog.String("helper", helper))
			}
		}
		return authn.Anonymous, nil
	}
	return authn.FromConfig(credentials), nil
}

// helper is the credential helper the docker config names for registry, if any.
func (k *keychain) helper(registry string) string {
	if k.config == nil {
		return ""
	}
	if helper, ok := k.config.CredentialHelpers[dockerauth.ResolveRegistryHost(registry)]; ok {
		return helper
	}
	return k.config.CredentialsStore
}

// warn logs that registry is used anonymously & why, once per registry per client.
func (k *keychain) warn(ctx context.Context, registry, message string, attrs ...slog.Attr) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.warned[registry] {
		return
	}
	k.warned[registry] = true
	attrs = append([]slog.Attr{slog.String("registry", registry)}, attrs...)
	k.logger.LogAttrs(ctx, slog.LevelWarn, message+", using the registry anonymously", attrs...)
}

func errorType(err error) string {
	return fmt.Sprintf("%T", err)
}
