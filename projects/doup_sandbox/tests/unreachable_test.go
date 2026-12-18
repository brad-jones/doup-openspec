package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// Scenarios: "Unreachable daemon" & "Strategy unavailable".
func TestUnreachableDaemon(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://127.0.0.1:9")
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	_, err := doupsandbox.OpenDocker(ctx, doupsandbox.DockerOptions{Reaper: doupsandbox.ReaperOptions{Disabled: true}})
	var unreachable *doupsandbox.DaemonUnreachableError
	require.True(t, errors.As(err, &unreachable), "%v", err)
	assert.Equal(t, "tcp://127.0.0.1:9", unreachable.Host)
}
