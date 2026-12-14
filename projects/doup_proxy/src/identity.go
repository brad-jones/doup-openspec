package src

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/crypto/argon2"
)

const (
	saltFile = "salt"
	saltSize = 32
)

// The argon2id parameters of cache identities: OWASP's minimum of 19 MiB & 2 passes. Slow on purpose, so a short
// secret can't be brute forced from the cache dir, & only paid once per secret when a session opens.
const (
	identityTime    = 2
	identityMemory  = 19 * 1024
	identityThreads = 1
	identitySize    = 32
)

// cacheSalt reads the salt shared by every proxy using the cache dir, creating it if need be. It's written aside &
// hard linked into place, so of two proxies creating it at once, one wins & both read the winner's.
func cacheSalt(dir string) ([]byte, error) {
	path := filepath.Join(dir, saltFile)
	if salt, err := readSalt(path); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return salt, err
	}
	salt := make([]byte, saltSize)
	_, _ = rand.Read(salt) // crypto/rand.Read never fails, it crashes the program instead.
	tmp, err := os.CreateTemp(dir, ".salt.*.tmp")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(salt)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return nil, err
	}
	if err := os.Link(tmp.Name(), path); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	return readSalt(path)
}

func readSalt(path string) ([]byte, error) {
	salt, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(salt) != saltSize {
		return nil, fmt.Errorf("the cache's salt %s is not %d bytes", path, saltSize)
	}
	return salt, nil
}

// cacheIdentity identifies a credential in the cache: argon2id of what the credential is (eg: `value:` & the secret's
// value), salted with the cache's salt, as hex. A secret's value can't be recovered from it.
func cacheIdentity(salt []byte, credential string) string {
	return hex.EncodeToString(argon2.IDKey([]byte(credential), salt, identityTime, identityMemory, identityThreads,
		identitySize))
}
