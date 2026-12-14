package tests

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// Scenarios: "Prune after a crash without a reaper" & "Live runs are left alone".
func TestPruneRemovesSessionsWithoutALiveReaper(t *testing.T) {
	pruning := open(t, noReaper)
	newSandbox(t, pruning, startGateway(t, pruning))
	reaped := open(t, doupsandbox.DockerOptions{})
	newSandbox(t, reaped, startGateway(t, reaped))
	require.NoError(t, reaped.WaitCleanup(timeout(t, 5*time.Minute)))
	abandoned, kill := crash(t, "crash-without-reaper")
	kill()
	abandonedContainers, abandonedNetworks := leftovers(t, abandoned)
	require.Len(t, abandonedContainers, 1)
	require.Len(t, abandonedNetworks, 1)
	abandonedNetwork := docker(t, "network", "inspect", "--format", "{{.Name}}", abandonedNetworks[0])[0]

	report, err := pruning.Prune(timeout(t, 5*time.Minute))
	require.NoError(t, err)
	assert.Subset(t, report.Containers, abandonedContainers)
	assert.Contains(t, report.Networks, abandonedNetwork)
	assertNothingLeft(t, abandoned)
	for _, rt := range []*doupsandbox.Runtime{reaped, pruning} {
		containers, networks := leftovers(t, rt.Session())
		assert.Len(t, containers, 1, "a gateway was pruned")
		assert.Len(t, networks, 1, "a network was pruned")
	}
}
