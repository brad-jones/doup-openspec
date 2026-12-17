package main

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func askApp(stdin io.Reader) (*app, *bytes.Buffer) {
	var stderr bytes.Buffer
	a := newApp(io.Discard, &stderr, nil)
	a.stdin = stdin
	return a, &stderr
}

// Scenario: "Answers".
func TestAskAnswers(t *testing.T) {
	cases := map[string]struct {
		input      string
		defaultYes bool
		want       bool
	}{
		"y":                  {"y\n", false, true},
		"YES":                {"YES\n", false, true},
		"n":                  {"n\n", true, false},
		"No":                 {"No\n", true, false},
		"empty, default yes": {"\n", true, true},
		"empty, default no":  {"\n", false, false},
		"spaces":             {"  yes  \n", false, true},
		"no newline":         {"y", false, true},
		"unknown, then y":    {"maybe\ny\n", false, true},
		"EOF":                {"", true, false},
		"unknown, then EOF":  {"maybe\n", true, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			a, _ := askApp(strings.NewReader(tc.input))
			got, err := a.ask(context.Background(), "Update?", tc.defaultYes)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestAskShowsTheQuestionAndItsDefault(t *testing.T) {
	a, stderr := askApp(strings.NewReader("maybe\nn\n"))
	_, err := a.ask(context.Background(), "Update doup?", true)
	require.NoError(t, err)
	assert.Equal(t, "Update doup? [Y/n] Please answer y or n.\nUpdate doup? [Y/n] ", stderr.String())

	a, stderr = askApp(strings.NewReader("\n"))
	_, err = a.ask(context.Background(), "Update doup?", false)
	require.NoError(t, err)
	assert.Equal(t, "Update doup? [y/N] ", stderr.String())
}

func TestAskReadsOnFromTheLastAnswer(t *testing.T) {
	a, _ := askApp(strings.NewReader("n\ny\n"))
	first, err := a.ask(context.Background(), "First?", true)
	require.NoError(t, err)
	second, err := a.ask(context.Background(), "Second?", false)
	require.NoError(t, err)
	assert.False(t, first)
	assert.True(t, second)
}

func TestAskReturnsStraightAwayWhenCancelled(t *testing.T) {
	reader, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })
	a, _ := askApp(reader)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	start := time.Now()
	_, err := a.ask(ctx, "Update?", true)
	require.ErrorIs(t, err, context.Canceled)
	assert.Less(t, time.Since(start), 5*time.Second)
}
