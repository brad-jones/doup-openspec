package src

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// masked replaces a secret's value, as doup_config shows it.
const masked = "<redacted>"

// imageReference is the shape of an image reference without credentials: a registry (& port), a path & a tag or
// digest. Anything else, eg: with a user & password, is never used as a label.
var imageReference = regexp.MustCompile(
	`^[A-Za-z0-9][A-Za-z0-9._-]*(:[0-9]+)?(/[A-Za-z0-9._-]+)*(:[A-Za-z0-9_][A-Za-z0-9._-]{0,127})?` +
		`(@[A-Za-z][A-Za-z0-9_+.-]*:[0-9A-Fa-f]{32,})?$`)

// safeText replaces the secrets of a run, to be used before anything of the runtime's reaches an event or a report.
type safeText struct {
	values []string
}

// newSafeText holds every secret value & repo credential of bot, longest first so a secret holding another is
// masked whole.
func newSafeText(bot *doupconfig.DoupBotConfigFile) *safeText {
	var values []string
	add := func(v string) {
		if v != "" {
			values = append(values, v)
		}
	}
	addAuth := func(auth *doupconfig.DoupBotRepoAuth) {
		if auth == nil {
			return
		}
		if auth.HTTPS != nil {
			add(auth.HTTPS.Pass)
		}
		if auth.SSH != nil {
			add(auth.SSH.Key)
		}
	}
	for _, secret := range bot.Secrets {
		add(string(secret.Value))
	}
	if bot.Auth != nil {
		if bot.Auth.HTTPS != nil {
			add(bot.Auth.HTTPS.Pass)
		}
		if bot.Auth.SSH != nil {
			add(bot.Auth.SSH.Key)
		}
	}
	for _, repo := range bot.Repos {
		addAuth(repo.Auth)
	}
	slices.SortFunc(values, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	return &safeText{values: slices.Compact(values)}
}

// mask hides every secret in s.
func (t *safeText) mask(s string) string {
	for _, v := range t.values {
		s = strings.ReplaceAll(s, v, masked)
	}
	return s
}

// imageLabel is image as a label: itself when it is a plain reference holding no secret, otherwise `image`.
func (t *safeText) imageLabel(image string) string {
	if !imageReference.MatchString(image) || t.mask(image) != image {
		return "image"
	}
	return image
}

// pullFailure is a failed image pull with only what's safe to show: the image & why it failed.
type pullFailure struct {
	image string
	cause error
}

func (e *pullFailure) Error() string { return fmt.Sprintf("failed to pull %s: %v", e.image, e.cause) }
func (e *pullFailure) Unwrap() error { return e.cause }

// pullError replaces an error holding an image pull error with a fresh chain of the image & its safe cause, so no raw
// runtime diagnostic is kept in it. Any other error is returned as it is.
func (t *safeText) pullError(err error) error {
	var pullErr *doupsandbox.ImagePullError
	if !errors.As(err, &pullErr) {
		return err
	}
	return &pullFailure{image: t.imageLabel(pullErr.Image), cause: pullErr.SafeCause()}
}

// taskError is why a task failed, safe to report: a pull's failure, or else a generic reason, never raw text.
func (t *safeText) taskError(err error) error {
	if err == nil {
		return nil
	}
	if safe := t.pullError(err); safe != err {
		return safe
	}
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	}
	return errors.New("the task failed")
}
