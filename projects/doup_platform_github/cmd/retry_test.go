package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func secondaryLimit(retryAfter *time.Duration) error {
	return &github.AbuseRateLimitError{
		Response:   &http.Response{Request: &http.Request{Method: "GET"}, StatusCode: 403},
		Message:    "slow down",
		RetryAfter: retryAfter,
	}
}

func seconds(n int) *time.Duration {
	d := time.Duration(n) * time.Second
	return &d
}

// retryToken is the token testRetrier masks in what it logs.
const retryToken = "ghp_retrytoken"

// testRetrier is a retrier whose waits are recorded rather than slept, & fail with sleepErr.
func testRetrier(logs *records, sleepErr error) (retrier, *[]time.Duration) {
	waits := &[]time.Duration{}
	return retrier{
		logger: slog.New(logs),
		mask:   failer{token: retryToken}.mask,
		sleep: func(_ context.Context, d time.Duration) error {
			*waits = append(*waits, d)
			return sleepErr
		},
	}, waits
}

// sends returns a send func answering with errs in turn, then success, & a count of its calls.
func sends(errs ...error) (func() (string, *github.Response, error), *int) {
	calls := 0
	return func() (string, *github.Response, error) {
		calls++
		if calls <= len(errs) {
			return "", nil, errs[calls-1]
		}
		return "ok", nil, nil
	}, &calls
}

func TestRetrySucceedsAfterASecondaryLimit(t *testing.T) {
	logs := &records{}
	r, waits := testRetrier(logs, nil)
	send, calls := sends(secondaryLimit(seconds(2)))
	value, _, err := retry(t.Context(), r, send)
	require.NoError(t, err)
	assert.Equal(t, "ok", value)
	assert.Equal(t, 2, *calls)
	assert.Equal(t, []time.Duration{2 * time.Second}, *waits)
	require.Len(t, logs.all(), 1)
	assert.Equal(t, slog.LevelWarn, logs.all()[0].Level)
}

func TestRetryMasksTheTokenInItsLog(t *testing.T) {
	logs := &records{}
	r, _ := testRetrier(logs, nil)
	send, _ := sends(&github.AbuseRateLimitError{
		Response:   &http.Response{Request: &http.Request{Method: "GET"}, StatusCode: 403},
		Message:    "slow down, Bearer " + retryToken,
		RetryAfter: seconds(1),
	})
	_, _, err := retry(t.Context(), r, send)
	require.NoError(t, err)
	require.Len(t, logs.all(), 1)
	assert.Equal(t, "slow down, Bearer ***", attrs(logs.all()[0])["err"])
}

func TestRetryWaitsAMinuteWhenGitHubDoesNotSay(t *testing.T) {
	r, waits := testRetrier(&records{}, nil)
	send, _ := sends(secondaryLimit(nil))
	_, _, err := retry(t.Context(), r, send)
	require.NoError(t, err)
	assert.Equal(t, []time.Duration{time.Minute}, *waits)
}

func TestRetryGivesUpOnALongWait(t *testing.T) {
	r, waits := testRetrier(&records{}, nil)
	send, calls := sends(secondaryLimit(seconds(600)))
	_, _, err := retry(t.Context(), r, send)
	var secondary *github.AbuseRateLimitError
	require.ErrorAs(t, err, &secondary)
	assert.Equal(t, 1, *calls)
	assert.Empty(t, *waits)
}

func TestRetryGivesUpOnTheFourthLimit(t *testing.T) {
	r, waits := testRetrier(&records{}, nil)
	limit := secondaryLimit(seconds(1))
	send, calls := sends(limit, limit, limit, limit)
	_, _, err := retry(t.Context(), r, send)
	var secondary *github.AbuseRateLimitError
	require.ErrorAs(t, err, &secondary)
	assert.Equal(t, 4, *calls)
	assert.Len(t, *waits, 3)
}

func TestRetryGivesUpWhenTheWaitIsCancelled(t *testing.T) {
	r, _ := testRetrier(&records{}, context.Canceled)
	send, calls := sends(secondaryLimit(seconds(1)))
	_, _, err := retry(t.Context(), r, send)
	var secondary *github.AbuseRateLimitError
	require.ErrorAs(t, err, &secondary)
	assert.Equal(t, 1, *calls)
}

func TestRetryReturnsAPrimaryLimitAtOnce(t *testing.T) {
	r, waits := testRetrier(&records{}, nil)
	send, calls := sends(&github.RateLimitError{Message: "used up"})
	_, _, err := retry(t.Context(), r, send)
	var primary *github.RateLimitError
	require.ErrorAs(t, err, &primary)
	assert.Equal(t, 1, *calls)
	assert.Empty(t, *waits)
}

func TestRetryReturnsOtherErrorsAtOnce(t *testing.T) {
	r, _ := testRetrier(&records{}, nil)
	boom := errors.New("boom")
	send, calls := sends(boom)
	_, _, err := retry(t.Context(), r, send)
	assert.Equal(t, boom, err)
	assert.Equal(t, 1, *calls)
}

func TestSleepEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assert.ErrorIs(t, sleep(ctx, time.Hour), context.Canceled)
	assert.NoError(t, sleep(t.Context(), time.Millisecond))
}
