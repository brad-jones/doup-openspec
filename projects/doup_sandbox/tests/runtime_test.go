package tests

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

func TestOpenAndClose(t *testing.T) {
	rt := open(t, noReaper)
	assert.Regexp(t, `^[0-9a-f]{16}$`, rt.Session())
}

// Scenarios: "Unreachable daemon" & "Strategy unavailable".
func TestUnreachableDaemon(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://127.0.0.1:9")
	_, err := doupsandbox.OpenDocker(timeout(t, time.Minute), noReaper)
	var unreachable *doupsandbox.DaemonUnreachableError
	require.True(t, errors.As(err, &unreachable), "%v", err)
	assert.Equal(t, "tcp://127.0.0.1:9", unreachable.Host)
}

// Scenarios: "Image by digest" & "Missing image".
func TestImages(t *testing.T) {
	rt := open(t, noReaper)
	sandbox := newSandbox(t, rt, nil)
	_, err := sandbox.Run(timeout(t, 5*time.Minute), doupsandbox.Spec{Image: image, Command: []string{"true"}})
	require.NoError(t, err)

	digests := docker(t, "image", "inspect", "--format", "{{range .RepoDigests}}{{println .}}{{end}}", image)
	var digest string
	for _, d := range digests {
		if strings.HasPrefix(d, "busybox@") || strings.HasPrefix(d, "docker.io/library/busybox@") {
			digest = "docker.io/library/busybox@" + strings.SplitN(d, "@", 2)[1]
		}
	}
	require.NotEmpty(t, digest, "busybox has no repo digest: %v", digests)
	result, err := sandbox.Run(
		timeout(t, 5*time.Minute),
		doupsandbox.Spec{Image: digest, Command: []string{"echo", "pinned"}},
	)
	require.NoError(t, err)
	assert.Equal(t, "pinned\n", string(result.Stdout))

	missing := "docker.io/library/busybox:doup-sandbox-does-not-exist"
	_, err = sandbox.Run(timeout(t, 5*time.Minute), doupsandbox.Spec{Image: missing})
	var pullErr *doupsandbox.ImagePullError
	require.True(t, errors.As(err, &pullErr), "%v", err)
	assert.Equal(t, missing, pullErr.Image)
}
