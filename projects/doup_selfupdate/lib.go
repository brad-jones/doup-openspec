// Package doupselfupdate finds doup's latest release on GitHub, downloads its archive for the running platform,
// verifies the archive's digest & build provenance, unpacks the doup executable & installs it over the running one.
// See README.md.
package doupselfupdate

import (
	"context"

	"github.com/brad-jones/doup-openspec/projects/doup_selfupdate/src"
)

const (
	DefaultRepo        = src.DefaultRepo
	DefaultAPIURL      = src.DefaultAPIURL
	DefaultUserAgent   = src.DefaultUserAgent
	DevelopmentVersion = src.DevelopmentVersion
	Issuer             = src.Issuer
	SANRegexp          = src.SANRegexp
	PredicateType      = src.PredicateType
)

type (
	Options  = src.Options
	Client   = src.Client
	Release  = src.Release
	Asset    = src.Asset
	Verifier = src.Verifier

	RateLimitError         = src.RateLimitError
	ResponseError          = src.ResponseError
	InvalidVersionError    = src.InvalidVersionError
	CorruptError           = src.CorruptError
	UnsupportedDigestError = src.UnsupportedDigestError
	ProvenanceError        = src.ProvenanceError
	UnpackError            = src.UnpackError
	NotWritableError       = src.NotWritableError
	BrokenExecutableError  = src.BrokenExecutableError
)

// New creates a Client. It reaches nothing until it's used.
func New(opts Options) *Client {
	return src.New(opts)
}

// AssetName is the name of the archive for a platform, eg "doup-linux-amd64.tar.gz" or "doup-windows-amd64.zip".
func AssetName(goos, goarch string) string {
	return src.AssetName(goos, goarch)
}

// Unpack returns the doup executable at the root of a verified archive.
func Unpack(a *Asset, archive []byte) ([]byte, error) {
	return src.Unpack(a, archive)
}

// Executable is the running executable, resolved through any symlink.
func Executable() (string, error) {
	return src.Executable()
}

// CheckWritable checks a file can be created beside exe, as Install needs to.
func CheckWritable(exe string) error {
	return src.CheckWritable(exe)
}

// Install proves executable is the doup of version, then swaps it in for exe atomically.
func Install(ctx context.Context, exe string, executable []byte, version string) error {
	return src.Install(ctx, exe, executable, version)
}

// CleanUp deletes the `.doup-old-` files beside exe, left by an earlier update on Windows, as far as it can.
func CleanUp(exe string) {
	src.CleanUp(exe)
}

// ManagedBy is the package manager exe looks installed by, or "" when none.
func ManagedBy(exe string) string {
	return src.ManagedBy(exe)
}

// IsDevelopment is whether a doup of version is a development build, which is never replaced.
func IsDevelopment(version string) bool {
	return src.IsDevelopment(version)
}
