package src

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateCloneOptionsRejectsBadOptionsUpFront(t *testing.T) {
	for name, c := range map[string]struct {
		options CloneOptions
		check   func(t *testing.T, err error)
	}{
		"negative depth": {
			CloneOptions{URL: "https://github.com/a/b.git", Destination: "/tmp/b", Depth: -1},
			func(t *testing.T, err error) { assert.ErrorContains(t, err, "must not be negative") },
		},
		"https auth for an ssh url": {
			CloneOptions{URL: "git@github.com:a/b.git", Destination: "/tmp/b", Auth: HTTPSAuth{User: "u", Pass: "p"}},
			func(t *testing.T, err error) {
				var mismatch *AuthMismatchError
				require.ErrorAs(t, err, &mismatch)
				assert.Equal(t, "https", mismatch.Auth)
			},
		},
		"ssh auth for an https url": {
			CloneOptions{URL: "https://u:secret@github.com/a/b.git", Destination: "/tmp/b", Auth: SSHAuth{Key: fakeKey}},
			func(t *testing.T, err error) {
				var mismatch *AuthMismatchError
				require.ErrorAs(t, err, &mismatch)
				assert.Equal(t, "ssh", mismatch.Auth)
				assert.NotContains(t, err.Error(), "secret")
			},
		},
		"empty url": {
			CloneOptions{URL: " ", Destination: "/tmp/b"},
			func(t *testing.T, err error) {
				var invalid *InvalidURLError
				assert.ErrorAs(t, err, &invalid)
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			options := c.options
			c.check(t, validateCloneOptions(&options))
		})
	}
}

func TestValidateCloneOptionsMakesARelativeDestinationAbsolute(t *testing.T) {
	cwd, err := os.Getwd()
	require.NoError(t, err)
	options := CloneOptions{URL: "https://github.com/a/b.git", Destination: "doup-clone-that-does-not-exist"}
	require.NoError(t, validateCloneOptions(&options))
	assert.Equal(t, filepath.Join(cwd, "doup-clone-that-does-not-exist"), options.Destination)
}
