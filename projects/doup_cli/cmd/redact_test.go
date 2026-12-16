package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
)

func newTestLogger(s *secrets) (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(newRedactHandler(s, slog.LevelDebug, slog.NewJSONHandler(&buf, nil))), &buf
}

// Scenario: "Token in an error".
func TestRedactionMasksSecretsEverywhereInARecord(t *testing.T) {
	s := &secrets{}
	s.add("ghp_secret", "")
	logger, buf := newTestLogger(s)

	logger.Error("push with ghp_secret failed",
		"error", errors.New("auth ghp_secret refused"),
		"value", doupconfig.SecretValue("ghp_secret"),
		slog.Group("req", slog.String("header", "Bearer ghp_secret"), slog.Group("deep", "token", "ghp_secret")),
	)
	assert.NotContains(t, buf.String(), "ghp_secret")
	var record map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &record))
	assert.Equal(t, "push with <redacted> failed", record["msg"])
	assert.Equal(t, "auth <redacted> refused", record["error"])
	assert.Equal(t, "Bearer <redacted>", record["req"].(map[string]any)["header"])
}

func TestRedactionMasksOtherValuesOnlyWhenTheyHoldASecret(t *testing.T) {
	s := &secrets{}
	s.add("ghp_secret")
	logger, buf := newTestLogger(s)

	logger.Info("running git",
		"args", []string{"push", "https://x:ghp_secret@github.com/acme/app"},
		"env", map[string]string{"TOKEN": "ghp_secret"},
		"counts", []int{1, 2},
	)
	assert.NotContains(t, buf.String(), "ghp_secret")
	var record map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &record))
	assert.Equal(t, "[push https://x:<redacted>@github.com/acme/app]", record["args"])
	assert.Equal(t, "map[TOKEN:<redacted>]", record["env"])
	assert.Equal(t, []any{1.0, 2.0}, record["counts"], "a value without a secret keeps its shape")
}

func TestRedactionAppliesToSecretsAddedLater(t *testing.T) {
	s := &secrets{}
	logger, buf := newTestLogger(s)
	logger = logger.With("token", "tok_later").WithGroup("g")
	s.add("tok_later")

	logger.Info("using tok_later", "again", "tok_later")
	assert.NotContains(t, buf.String(), "tok_later")
	assert.Contains(t, buf.String(), `"token":"<redacted>"`)
	assert.Contains(t, buf.String(), `"g":{"again":"<redacted>"}`)
}

func TestRedactionMasksTheLongestSecretFirst(t *testing.T) {
	s := &secrets{}
	s.add("abc", "abcdef")
	assert.Equal(t, "<redacted> & <redacted>", s.mask("abcdef & abc"))
}

func TestRedactionIsSafeConcurrently(t *testing.T) {
	s := &secrets{}
	logger, _ := newTestLogger(s)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for j := range 50 {
				s.add(string(rune('a'+i)) + string(rune('a'+j)))
				logger.InfoContext(context.Background(), "msg", "k", "v")
			}
		})
	}
	wg.Wait()
}

func TestRedactionFiltersByLevel(t *testing.T) {
	logger, buf := newTestLogger(&secrets{})
	logger.Log(context.Background(), levelTrace, "hidden")
	assert.Empty(t, buf.String())
}
