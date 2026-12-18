package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupregistry "github.com/brad-jones/doup-openspec/projects/doup_registry"
)

// The tests below reach public registries anonymously over the network.

func TestPublicRegistries(t *testing.T) {
	dockerConfig(t, map[string]any{})
	client := doupregistry.New(doupregistry.Options{})

	cases := map[string]struct{ repository, tag string }{
		"ghcr.io":    {"ghcr.io/oras-project/oras", "latest"},
		"Docker Hub": {"docker.io/library/busybox", "stable"},
	}
	for registry, tc := range cases {
		t.Run(registry, func(t *testing.T) {
			tags, err := client.ListTags(context.Background(), tc.repository)
			require.NoError(t, err)
			assert.Contains(t, tags, tc.tag)

			digest, err := client.Resolve(context.Background(), tc.repository, tc.tag)
			require.NoError(t, err)

			// The digest is the multi-platform image's index, not one platform's manifest.
			ref, err := name.NewDigest(tc.repository + "@" + digest)
			require.NoError(t, err)
			descriptor, err := remote.Get(ref)
			require.NoError(t, err)
			assert.True(t, descriptor.MediaType.IsIndex(), "%s is a %s", digest, descriptor.MediaType)
		})
	}
}

func TestMissingRepositoryOnGHCR(t *testing.T) {
	dockerConfig(t, map[string]any{})

	_, err := doupregistry.New(doupregistry.Options{}).
		ListTags(context.Background(), "ghcr.io/brad-jones/doup-registry-test-does-not-exist")
	var unauthorized *doupregistry.UnauthorizedError
	require.ErrorAs(t, err, &unauthorized)
	assert.Contains(t, err.Error(), "may not exist or may not be public")
}

// dockerConfig points DOCKER_CONFIG at a temp dir holding config as its config.json.
func dockerConfig(t *testing.T, config map[string]any) {
	t.Helper()
	dir := t.TempDir()
	data, err := json.Marshal(config)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), data, 0o600))
	t.Setenv("DOCKER_CONFIG", dir)
	t.Setenv("DOCKER_AUTH_CONFIG", "")
}
