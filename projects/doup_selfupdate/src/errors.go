package src

import (
	"fmt"
	"net/http"
)

// RateLimitError is GitHub refusing a request (`403` or `429`), almost always because of its rate limit.
type RateLimitError struct {
	URL    string
	Status int
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("GitHub refused %s (%d %s), probably because of its rate limit: set GITHUB_TOKEN & try again",
		e.URL, e.Status, http.StatusText(e.Status))
}

// ResponseError is any other request that didn't succeed.
type ResponseError struct {
	URL    string
	Status int
}

func (e *ResponseError) Error() string {
	return fmt.Sprintf("GET %s: unexpected status %d %s", e.URL, e.Status, http.StatusText(e.Status))
}

// InvalidVersionError is a latest release whose tag isn't a version.
type InvalidVersionError struct {
	Tag string
	Err error
}

func (e *InvalidVersionError) Error() string {
	return fmt.Sprintf("the latest release's tag %q isn't a version: %v", e.Tag, e.Err)
}

func (e *InvalidVersionError) Unwrap() error { return e.Err }

// CorruptError is a downloaded archive that doesn't match the digest GitHub gives for it.
type CorruptError struct {
	Asset string
	Got   string // the downloaded archive's digest, eg "sha256:<hex>"
	Want  string // GitHub's digest of it
}

func (e *CorruptError) Error() string {
	return fmt.Sprintf("the download of %s is corrupt: its digest is %s, but GitHub gives %s", e.Asset, e.Got, e.Want)
}

// UnsupportedDigestError is a digest GitHub gives with an algorithm other than `sha256`, which can't be checked.
type UnsupportedDigestError struct {
	Asset  string
	Digest string
}

func (e *UnsupportedDigestError) Error() string {
	return fmt.Sprintf("can't check the digest %q GitHub gives for %s: only sha256 digests can be checked",
		e.Digest, e.Asset)
}

// ProvenanceError is an archive whose build provenance couldn't be verified: GitHub has no attestation of it, or none
// of its attestations passes the verification policy.
type ProvenanceError struct {
	Digest string // the archive's digest, eg "sha256:<hex>"
	Err    error
}

func (e *ProvenanceError) Error() string {
	return fmt.Sprintf("the build provenance of the archive %s couldn't be verified: %v", e.Digest, e.Err)
}

func (e *ProvenanceError) Unwrap() error { return e.Err }

// UnpackError is an archive that can't be unpacked, or that holds no doup executable at its root (Err nil).
type UnpackError struct {
	Archive string
	Name    string // the executable looked for, eg "doup"
	Err     error
}

func (e *UnpackError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("%s holds no %s at its root", e.Archive, e.Name)
	}
	return fmt.Sprintf("failed to unpack %s: %v", e.Archive, e.Err)
}

func (e *UnpackError) Unwrap() error { return e.Err }

// NotWritableError is an executable whose dir the running user can't create a file in, so it can't be replaced.
type NotWritableError struct {
	Executable string
	Err        error
}

func (e *NotWritableError) Error() string {
	return fmt.Sprintf("can't replace %s, as its dir isn't writable (%v): run doup as a user who can write there, "+
		"or download the release from its page", e.Executable, e.Err)
}

func (e *NotWritableError) Unwrap() error { return e.Err }

// BrokenExecutableError is a new executable that, run with `--version`, didn't exit `0` or didn't report the release's
// version. The old executable is left as it was.
type BrokenExecutableError struct {
	Version  string // the release's version
	Reported string // what it wrote to stdout, trimmed
	Err      error  // why it failed to run, nil when it ran but reported another version
}

func (e *BrokenExecutableError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("the new doup %s doesn't work: running it with --version failed (it reported %q): %v",
			e.Version, e.Reported, e.Err)
	}
	return fmt.Sprintf("the new doup %s doesn't work: it reported %q for --version, not %q",
		e.Version, e.Reported, versionLine(e.Version))
}

func (e *BrokenExecutableError) Unwrap() error { return e.Err }
