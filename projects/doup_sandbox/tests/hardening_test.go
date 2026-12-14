package tests

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

func TestHardening(t *testing.T) {
	rt := open(t, noReaper)
	sandbox := newSandbox(t, rt, nil)

	t.Run("No capabilities by default", func(t *testing.T) {
		report := runProbe(t, sandbox, doupsandbox.Spec{})
		assert.Equal(t, 0, report.EUID)
		assert.Equal(t, "0000000000000000", report.Capabilities)
	})

	t.Run("Granted capability", func(t *testing.T) {
		report := runProbe(t, sandbox, doupsandbox.Spec{Capabilities: []string{"CHOWN"}})
		assert.Equal(t, "0000000000000001", report.Capabilities, "CAP_CHOWN is bit 0")
	})

	t.Run("Setuid binary", func(t *testing.T) {
		report := runProbe(t, sandbox, doupsandbox.Spec{Capabilities: []string{"SETUID", "SETGID"}},
			"-setuid-copy-as", "65534")
		assert.Equal(t, 65534, report.EUID, "no-new-privileges ignores the setuid bit")
		assert.Equal(t, "0000000000000000", report.Capabilities)
	})

	t.Run("NET_RAW asked for", func(t *testing.T) {
		for _, capability := range []string{"NET_RAW", "CAP_NET_ADMIN", "all"} {
			_, err := sandbox.Run(t.Context(), doupsandbox.Spec{Image: image, Capabilities: []string{capability}})
			var invalid *doupsandbox.InvalidSpecError
			require.True(t, errors.As(err, &invalid), "%s: %v", capability, err)
			assert.Contains(t, invalid.Error(), capability)
		}
		assert.Empty(t, jobsOf(t, rt.Session()))
	})

	t.Run("Raw socket", func(t *testing.T) {
		report := runProbe(t, sandbox, doupsandbox.Spec{}, "-raw")
		assert.Equal(t, "operation not permitted", report.Attempts["raw"])
	})
}
