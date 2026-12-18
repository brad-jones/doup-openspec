//go:build !preview

package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Scenario: "Release build".
func TestAReleaseBuildHasNoPreviewCommand(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "preview-progress")

	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "unknown command")
	assert.Empty(t, extraCommands)
}
