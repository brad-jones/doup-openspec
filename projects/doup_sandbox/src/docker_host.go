package src

import (
	"fmt"
	"os"
	"strings"

	dockercontext "github.com/docker/go-sdk/context"
	"github.com/moby/moby/client"
)

// contextHost finds the daemon the way the docker CLI does. It's empty when the client's own defaults apply, ie:
// `DOCKER_HOST` (& `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH`) or the platform's default socket. Otherwise it's the
// host of the current context: `DOCKER_CONTEXT`, else `currentContext` in `$DOCKER_CONFIG/config.json`.
func contextHost() (string, error) {
	if host := os.Getenv(client.EnvOverrideHost); host != "" {
		return "", checkHost(host)
	}
	name, err := dockercontext.Current()
	if err != nil {
		return "", fmt.Errorf("find the current docker context: %w", err)
	}
	if name == dockercontext.DefaultContextName {
		return "", nil
	}
	host, err := dockercontext.DockerHostFromContext(name)
	if err != nil {
		return "", fmt.Errorf("read the docker context %q: %w", name, err)
	}
	return host, checkHost(host)
}

// checkHost refuses a daemon address the client can't use.
func checkHost(host string) error {
	if strings.HasPrefix(host, "ssh://") {
		return fmt.Errorf("the docker host %q is reached over ssh://, which isn't supported", host)
	}
	return nil
}

// clientOptions connect to the daemon found by contextHost.
func clientOptions() ([]client.Opt, error) {
	host, err := contextHost()
	if err != nil {
		return nil, err
	}
	options := []client.Opt{client.FromEnv}
	if host != "" {
		options = append(options, client.WithHost(host))
	}
	return options, nil
}
