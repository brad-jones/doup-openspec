package tests

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A component that doesn't implement every export doesn't build.
func TestMissingHandler(t *testing.T) {
	cmd := exec.Command("go", "build", "-tags", "missinghandler", "-o", filepath.Join(buildDir, "missinghandler"),
		"./missinghandler")
	out, err := cmd.CombinedOutput()
	require.Error(t, err, "missinghandler built, but it doesn't implement DiscoverDeps")
	assert.Contains(t, string(out), "missing method DiscoverDeps")
}
