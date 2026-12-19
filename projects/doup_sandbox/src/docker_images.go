package src

import (
	"context"
	"errors"

	dockerconfig "github.com/docker/go-sdk/config"
)

// ensureImage pulls image unless the daemon already has it, by tag or digest as given. Concurrent requests for the same
// image share one inspection & pull, which carry on (until the strategy is closed) when a caller gives up waiting.
func (s *dockerStrategy) ensureImage(ctx context.Context, image string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	shared := s.pulls.DoChan(image, func() (any, error) {
		if _, err := s.client.ImageInspect(s.ctx, image); err == nil {
			return nil, nil
		} else if !isNotFound(err) {
			return nil, &ImagePullError{Image: image, Err: &inspectError{err}}
		}
		return nil, s.pull(s.ctx, image)
	})
	select {
	case result := <-shared:
		return result.Err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// localImage is the ID the daemon has for ref, the digest it can be run by, without pulling.
func (s *dockerStrategy) localImage(ctx context.Context, ref string) (string, bool, error) {
	inspected, err := s.client.ImageInspect(ctx, ref)
	if err != nil {
		if isNotFound(err) {
			return "", false, nil
		}
		return "", false, err
	}
	return inspected.ID, true, nil
}

// imageLabels are the labels of the image the daemon has for ref, from its config.
func (s *dockerStrategy) imageLabels(ctx context.Context, ref string) (map[string]string, error) {
	inspected, err := s.client.ImageInspect(ctx, ref)
	if err != nil {
		return nil, err
	}
	if inspected.Config == nil {
		return nil, nil
	}
	return inspected.Config.Labels, nil
}

// registryAuth is the encoded credentials for image's registry, as the docker CLI would use them
// (`$DOCKER_CONFIG/config.json`: `auths`, `credsStore` & `credHelpers`), empty to pull anonymously.
func (s *dockerStrategy) registryAuth(ctx context.Context, image string) string {
	config, err := dockerconfig.Load()
	if errors.Is(err, dockerconfig.ErrConfigFileNotFound) {
		config, err = dockerconfig.Config{}, nil
	}
	if err != nil {
		s.logger.WarnContext(ctx, "failed to read the docker config, pulling anonymously", "image", image, "error", err)
		return ""
	}
	registry, auth, err := config.AuthConfigForImage(image)
	if err != nil {
		if !errors.Is(err, dockerconfig.ErrCredentialsNotFound) {
			s.logger.WarnContext(ctx, "failed to get registry credentials, pulling anonymously",
				"image", image, "registry", registry, "error", err)
		}
		return ""
	}
	if auth.Username == "" && auth.Password == "" && auth.Auth == "" && auth.IdentityToken == "" &&
		auth.RegistryToken == "" {
		return ""
	}
	encoded, err := dockerconfig.EncodeBase64(auth)
	if err != nil {
		s.logger.WarnContext(ctx, "failed to encode registry credentials, pulling anonymously",
			"image", image, "error", err)
		return ""
	}
	return encoded
}
