package tests

import (
	"os"
	"testing"
)

// skipIfDockerDisabled skips the test when the runner says it can't run Linux containers, by setting
// DOUP_TEST_DOCKER=false (eg: GitHub's Windows & macOS runners). Only Linux is tested with Docker, see
// docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md.
func skipIfDockerDisabled(t *testing.T) {
	t.Helper()
	if dockerDisabled() {
		t.Skip("DOUP_TEST_DOCKER=false: this runner can't run Linux containers")
	}
}

func dockerDisabled() bool {
	return os.Getenv("DOUP_TEST_DOCKER") == "false"
}
