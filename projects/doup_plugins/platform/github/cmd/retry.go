package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/go-github/v94/github"
)

const (
	// maxSecondaryRetries is how many times a request is sent again after a secondary rate limit.
	maxSecondaryRetries = 3
	// maxSecondaryWait is the longest the plugin waits out a secondary rate limit, & how long it waits when GitHub
	// doesn't say.
	maxSecondaryWait = time.Minute
)

// retrier sends requests again after GitHub's secondary rate limits.
type retrier struct {
	logger *slog.Logger
	// sleep waits for d, or fails when ctx ends first.
	sleep func(ctx context.Context, d time.Duration) error
	// mask hides the token in GitHub's text before it is logged, see failer.mask.
	mask func(text string) string
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// retry calls send, & calls it again after a secondary rate limit, waiting as long as GitHub asks, or a minute when it
// doesn't say, up to maxSecondaryRetries times. A longer wait, one limit too many or ctx ending returns the limit's
// error. A rate-limited request wasn't processed, so sending it again is safe whatever it does. A primary rate limit
// is returned at once: go-github then refuses requests until it resets.
func retry[T any](
	ctx context.Context,
	r retrier,
	send func() (T, *github.Response, error),
) (T, *github.Response, error) {
	for attempt := 0; ; attempt++ {
		value, resp, err := send()
		var secondary *github.AbuseRateLimitError
		if !errors.As(err, &secondary) || attempt == maxSecondaryRetries {
			return value, resp, err
		}
		wait := maxSecondaryWait
		if secondary.RetryAfter != nil {
			wait = max(*secondary.RetryAfter, 0)
		}
		if wait > maxSecondaryWait {
			return value, resp, err
		}
		r.logger.WarnContext(ctx, "GitHub rate limited the plugin, retrying",
			"retry", attempt+1, "wait", wait.String(), "err", r.mask(secondary.Message))
		if sleepErr := r.sleep(ctx, wait); sleepErr != nil {
			return value, resp, err
		}
	}
}
