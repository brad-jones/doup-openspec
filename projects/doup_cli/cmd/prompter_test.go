package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingTB records the errors of a test instead of failing it.
type recordingTB struct {
	testing.TB
	errors []string
}

func (r *recordingTB) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func TestTheFakePrompterAnswersInOrderAndRecordsEverything(t *testing.T) {
	f := &fakePrompter{t: t, script: []answer{
		{kind: "confirm", title: "replace", value: true},
		{kind: "select", title: "platform", value: "github"},
		{kind: "input", title: "repository", value: "acme"},
		{kind: "input", title: "repository", value: "acme/app"},
		{kind: "multiselect", title: "ecosystems", value: []string{"go"}},
		{kind: "password", title: "token", err: errCancelled},
	}}
	ctx := t.Context()
	yes, err := f.confirm(ctx, "doup.json already exists, replace it?", false)
	require.NoError(t, err)
	assert.True(t, yes)
	f.info("hello")
	platform, err := f.selectOne(ctx, "Which platform?", []choice{{value: "github", label: "GitHub"}}, "github")
	require.NoError(t, err)
	assert.Equal(t, "github", platform)
	repository, err := f.input(ctx, inputQuestion{title: "Which repository?", validate: func(s string) error {
		if s == "acme" {
			return errors.New("not an owner/name")
		}
		return nil
	}})
	require.NoError(t, err)
	assert.Equal(t, "acme/app", repository)
	ecosystems, err := f.selectMany(ctx, "Which ecosystems?", nil, []string{"go"}, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"go"}, ecosystems)
	f.warn("careful")
	_, err = f.password(ctx, "Paste a token")
	assert.ErrorIs(t, err, errCancelled)
	f.done()

	assert.Equal(t, []string{"confirm", "select", "input", "input", "multiselect", "password"}, kinds(f.questions))
	assert.Equal(t, false, f.questions[0].def)
	assert.Equal(t, "github", f.questions[1].def)
	assert.Equal(t, []string{"info: hello", "invalid: not an owner/name", "warn: careful"}, f.messages)
}

func TestTheFakePrompterFailsOnAnUnexpectedQuestion(t *testing.T) {
	tb := &recordingTB{TB: t}
	f := &fakePrompter{t: tb, script: []answer{{kind: "confirm", title: "replace", value: true}}}
	_, err := f.selectOne(t.Context(), "Which platform?", nil, "")
	assert.ErrorIs(t, err, errCancelled)
	_, err = f.confirm(t.Context(), "Write these files?", true)
	assert.ErrorIs(t, err, errCancelled)
	assert.Len(t, tb.errors, 2)

	tb = &recordingTB{TB: t}
	f = &fakePrompter{t: tb, script: []answer{{kind: "confirm", title: "replace", value: true}}}
	f.done()
	assert.Len(t, tb.errors, 1, "an answer left over fails the test")
}

func kinds(questions []question) []string {
	out := make([]string, len(questions))
	for i, q := range questions {
		out[i] = q.kind
	}
	return out
}

func TestSpinWaitsForItsFunctionOnceCancelled(t *testing.T) {
	var out bytes.Buffer
	p := newHuhPrompter(nil, &out, colorprofile.NoTTY)
	ctx, cancel := context.WithCancel(t.Context())
	var finished atomic.Bool
	failure := errors.New("resolving stopped")
	interrupted, err := p.spin(ctx, "Resolving", func(ctx context.Context) error {
		cancel()
		<-ctx.Done()
		// Still working a while after the cancellation, eg: cleaning up.
		time.Sleep(3 * spinnerInterval)
		finished.Store(true)
		return failure
	})
	assert.True(t, finished.Load(), "spin returned before its function did")
	assert.True(t, interrupted)
	assert.ErrorIs(t, err, failure)
	assert.Contains(t, out.String(), "Resolving")
	assert.Contains(t, out.String(), "(stopping)")
}

func TestSpinReturnsItsFunctionsResult(t *testing.T) {
	p := newHuhPrompter(nil, &bytes.Buffer{}, colorprofile.NoTTY)
	interrupted, err := p.spin(t.Context(), "Resolving", func(context.Context) error { return nil })
	assert.False(t, interrupted)
	assert.NoError(t, err)
}

func TestAQuestionAskedOnceCancelledIsCancelled(t *testing.T) {
	p := newHuhPrompter(&bytes.Buffer{}, &bytes.Buffer{}, colorprofile.NoTTY)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := p.confirm(ctx, "Write these files?", true)
	assert.ErrorIs(t, err, errCancelled)
}

func TestTheMaskedPrompterMasksEverySecret(t *testing.T) {
	f := &fakePrompter{t: t}
	s := &secrets{}
	s.add("hunter2")
	p := maskedPrompter{prompter: f, secrets: s}
	p.info("a hunter2")
	p.warn("b hunter2")
	p.success("c hunter2")
	p.errorf("d %s", "hunter2")
	p.note("e hunter2", "f hunter2")
	assert.Equal(t, []string{
		"info: a <redacted>", "warn: b <redacted>", "success: c <redacted>", "error: d <redacted>",
		"note: e <redacted>\nf <redacted>",
	}, f.messages)
}
