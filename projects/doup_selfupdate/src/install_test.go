package src

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsDevelopment(t *testing.T) {
	assert.True(t, IsDevelopment("0.0.0-dev"))
	assert.True(t, IsDevelopment("foo"))
	assert.True(t, IsDevelopment(""))
	assert.False(t, IsDevelopment("0.1.2"))
	assert.False(t, IsDevelopment("1.0.0-rc.1"))
}
