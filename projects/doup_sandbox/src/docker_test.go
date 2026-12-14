package src

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSupportsSandboxes(t *testing.T) {
	for version, supported := range map[string]bool{
		"29.1.0": true, "28.0.0": true, "28.0.0-rc.1": true, "27.5.1": false, "20.10.7": false, "": false, "dev": false,
	} {
		assert.Equal(t, supported, supportsSandboxes(version), version)
	}
}

// Scenario: "Old engine".
func TestAnOldEngineIsRefused(t *testing.T) {
	cli := fakeDaemonServer(t, "27.5.1", func(w http.ResponseWriter, _ *http.Request, _ string) { notFound(w) })
	_, err := newDockerStrategy(t.Context(), cli, DockerOptions{})
	var tooOld *EngineTooOldError
	require.True(t, errors.As(err, &tooOld))
	assert.Equal(t, "Docker Engine 28 or newer is needed to isolate sandboxes, found 27.5.1", err.Error())
}
