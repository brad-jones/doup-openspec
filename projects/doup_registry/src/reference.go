package src

import (
	"errors"
	"regexp"

	"github.com/google/go-containerregistry/pkg/name"
)

// tagPattern is the OCI tag grammar.
var tagPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

var errHasTagOrDigest = errors.New("a repository must not have a tag or digest")

// parseRepository reads repository as docker does: the first component is the registry when it holds a `.` or `:`, or
// is `localhost`, else it is Docker Hub, where a one-component name is in `library/`.
func parseRepository(repository string) (name.Repository, error) {
	parsed, err := name.NewRepository(repository)
	if err == nil {
		return parsed, nil
	}
	// A valid reference that isn't a valid repository has a tag or digest.
	if _, refErr := name.ParseReference(repository); refErr == nil {
		err = errHasTagOrDigest
	}
	return name.Repository{}, &InvalidReferenceError{Repository: repository, Err: err}
}

// parseTag reads repository & tag as one tagged reference.
func parseTag(repository, tag string) (name.Tag, error) {
	parsed, err := parseRepository(repository)
	if err != nil {
		var invalid *InvalidReferenceError
		if errors.As(err, &invalid) {
			invalid.Tag = tag
		}
		return name.Tag{}, err
	}
	if !tagPattern.MatchString(tag) {
		return name.Tag{}, &InvalidReferenceError{
			Repository: repository,
			Tag:        tag,
			Err:        errors.New("a tag must match [A-Za-z0-9_][A-Za-z0-9_.-]{0,127}"),
		}
	}
	return parsed.Tag(tag), nil
}
