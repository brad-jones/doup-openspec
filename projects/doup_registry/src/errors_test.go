package src

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClassify(t *testing.T) {
	cases := map[string]struct {
		err  error
		want any
	}{
		"401":              {&transport.Error{StatusCode: http.StatusUnauthorized}, &UnauthorizedError{}},
		"403":              {&transport.Error{StatusCode: http.StatusForbidden}, &UnauthorizedError{}},
		"404":              {&transport.Error{StatusCode: http.StatusNotFound}, &NotFoundError{}},
		"NAME_UNKNOWN":     {diagnostic(http.StatusBadRequest, transport.NameUnknownErrorCode), &NotFoundError{}},
		"MANIFEST_UNKNOWN": {diagnostic(http.StatusBadRequest, transport.ManifestUnknownErrorCode), &NotFoundError{}},
		"500":              {&transport.Error{StatusCode: http.StatusInternalServerError}, &RequestError{}},
		"network":          {errors.New("connection refused"), &RequestError{}},
		"wrapped 404":      {wrap(&transport.Error{StatusCode: http.StatusNotFound}), &NotFoundError{}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := classify(context.Background(), "ghcr.io/acme/plugin", "1.2.3", tc.err)
			assert.IsType(t, tc.want, err)
			assert.ErrorIs(t, err, tc.err, "the cause is kept")
			assert.Contains(t, err.Error(), "ghcr.io/acme/plugin:1.2.3")
		})
	}
}

func TestClassifyDoneContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := classify(ctx, "ghcr.io/acme/plugin", "", &transport.Error{StatusCode: http.StatusNotFound})
	assert.ErrorIs(t, err, context.Canceled)
}

func TestUnauthorizedErrorSaysWhy(t *testing.T) {
	err := &UnauthorizedError{Repository: "ghcr.io/acme/plugin", Err: errors.New("denied")}
	assert.Contains(t, err.Error(), "may not exist or may not be public")
	assert.Contains(t, err.Error(), "docker login")
}

func TestRequestErrorNamesTheCall(t *testing.T) {
	assert.Equal(t, "failed to list the tags of ghcr.io/acme/plugin: boom",
		(&RequestError{Repository: "ghcr.io/acme/plugin", Err: errors.New("boom")}).Error())
	assert.Equal(t, "failed to resolve ghcr.io/acme/plugin:1.0: boom",
		(&RequestError{Repository: "ghcr.io/acme/plugin", Tag: "1.0", Err: errors.New("boom")}).Error())
}

func diagnostic(status int, code transport.ErrorCode) *transport.Error {
	return &transport.Error{StatusCode: status, Errors: []transport.Diagnostic{{Code: code}}}
}

func wrap(err error) error { return errors.Join(errors.New("context"), err) }

func TestParseRepository(t *testing.T) {
	cases := map[string]struct{ registry, repository string }{
		"localhost:5000/acme/doup-npm": {"localhost:5000", "acme/doup-npm"},
		"ghcr.io/acme/doup-npm":        {"ghcr.io", "acme/doup-npm"},
		"docker.io/library/busybox":    {"index.docker.io", "library/busybox"},
		"docker.io/busybox":            {"index.docker.io", "library/busybox"},
		"acme/plugin":                  {"index.docker.io", "acme/plugin"},
	}
	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			repo, err := parseRepository(input)
			require.NoError(t, err)
			assert.Equal(t, want.registry, repo.RegistryStr())
			assert.Equal(t, want.repository, repo.RepositoryStr())
		})
	}
}

func TestParseRepositoryRejects(t *testing.T) {
	cases := map[string]string{
		"ghcr.io/acme/doup-npm:1.2.3":                  "must not have a tag or digest",
		"ghcr.io/acme/doup-npm@sha256:" + sixtyFourHex: "must not have a tag or digest",
		"ghcr.io/Acme/UPPER":                           "",
		"":                                             "",
	}
	for input, reason := range cases {
		t.Run(input, func(t *testing.T) {
			_, err := parseRepository(input)
			var invalid *InvalidReferenceError
			require.ErrorAs(t, err, &invalid)
			assert.Equal(t, input, invalid.Repository)
			assert.Contains(t, err.Error(), reason)
		})
	}
}

func TestParseTag(t *testing.T) {
	ref, err := parseTag("ghcr.io/acme/doup-npm", "1.2.3")
	require.NoError(t, err)
	assert.Equal(t, "ghcr.io/acme/doup-npm:1.2.3", ref.String())

	for _, tag := range []string{"^1.2", "", "-leading", "a b"} {
		t.Run(tag, func(t *testing.T) {
			_, err := parseTag("ghcr.io/acme/doup-npm", tag)
			var invalid *InvalidReferenceError
			require.ErrorAs(t, err, &invalid)
			assert.Equal(t, tag, invalid.Tag)
		})
	}

	_, err = parseTag("ghcr.io/acme/doup-npm:1.0", "1.2.3")
	var invalid *InvalidReferenceError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "1.2.3", invalid.Tag)
}

const sixtyFourHex = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
