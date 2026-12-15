package src

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenario: Empty command, & every other problem.
func TestValidateRunRequest(t *testing.T) {
	assert.Equal(t, []string{"the command is empty"}, validateRunRequest(doupplugin.RunRequest{Image: "busybox"}))

	relative := "workspace"
	assert.Equal(t, []string{
		"the image is empty", "the command is empty", `the working dir "workspace" isn't absolute`,
		"an env var's name is empty", "the env var name \"A=B\" holds `=`",
	}, validateRunRequest(doupplugin.RunRequest{
		Image: " ", WorkingDir: &relative, Env: map[string]string{"": "x", "A=B": "y", "OK": "z"},
	}))

	absolute := "/workspace/sub"
	assert.Empty(t, validateRunRequest(doupplugin.RunRequest{
		Image: "busybox", Command: []string{"true"}, WorkingDir: &absolute, Env: map[string]string{"A": "1"},
	}))
}

func TestToolEnvOrder(t *testing.T) {
	assert.Equal(t, []string{
		"A=1", "HTTPS_PROXY=http://elsewhere:8080", "Z=2", "HTTPS_PROXY=http://doup-proxy:3128",
	}, toolEnv(map[string]string{"Z": "2", "A": "1", "HTTPS_PROXY": "http://elsewhere:8080"},
		[]string{"HTTPS_PROXY=http://doup-proxy:3128"}))
}

// The slot admits tools only during an update, & its end awaits every tool it admitted.
func TestUpdateSlot(t *testing.T) {
	var s updateSlot
	_, _, ok := s.admit()
	assert.False(t, ok, "no update")

	s.begin()
	var running, finished atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		ctx, done, ok := s.admit()
		require.True(t, ok)
		running.Add(1)
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer done()
			<-ctx.Done() // A tool, killed when the update ends.
			time.Sleep(10 * time.Millisecond)
			finished.Add(1)
		}()
	}
	s.end()
	assert.Equal(t, running.Load(), finished.Load(), "every admitted tool is gone once the update has ended")
	_, _, ok = s.admit()
	assert.False(t, ok, "after the update")
	wg.Wait()
}

func TestUpdateSlotConcurrentAdmitAndEnd(t *testing.T) {
	for range 50 {
		var s updateSlot
		s.begin()
		var admitted, gone atomic.Int32
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				ctx, done, ok := s.admit()
				if !ok {
					return
				}
				admitted.Add(1)
				<-ctx.Done()
				gone.Add(1)
				done()
			})
		}
		s.end()
		assert.Equal(t, admitted.Load(), gone.Load())
		wg.Wait()
	}
}

// Scenario: During discovery, & a late `host.run` refused: through a fake plugin calling the host.
func TestHostRunNotPermitted(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{Dir: t.TempDir()})
	run := func() error {
		return fake.imports.Call(t.Context(), "host.run", map[string]any{"request": map[string]any{
			"image": "busybox", "command": []string{"true"},
		}}, nil)
	}
	require.ErrorIs(t, run(), doupplugin.ErrRunNotPermitted, "no update in flight")

	fake.on("applyUpdates", answer(nil))
	require.NoError(t, (&EcosystemContainer{c}).ApplyUpdates(t.Context(), dep, "2.0.0"))
	require.ErrorIs(t, run(), doupplugin.ErrRunNotPermitted, "after the update")

	_, fake = testContainer(t, roleEcosystem, &Workspace{ReadOnly: true})
	require.ErrorIs(t, fake.imports.Call(t.Context(), "host.run", map[string]any{"request": map[string]any{
		"image": "busybox", "command": []string{"true"},
	}}, nil), doupplugin.ErrRunNotPermitted, "a read-only container")
}

func TestHostRunInvalidRequest(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{Dir: t.TempDir()})
	errs := make(chan error, 1)
	fake.on("applyUpdates", func(ctx context.Context, _ json.RawMessage) (any, error) {
		errs <- fake.imports.Call(ctx, "host.run", map[string]any{"request": map[string]any{
			"image": "busybox", "command": []string{},
		}}, nil)
		return nil, nil
	})
	require.NoError(t, (&EcosystemContainer{c}).ApplyUpdates(t.Context(), dep, "2.0.0"))
	err := <-errs
	require.ErrorIs(t, err, doupplugin.ErrRunInvalidRequest)
	var rpcErr *doupjsonrpc.Error
	require.ErrorAs(t, err, &rpcErr)
	assert.JSONEq(t, `{"problems":["the command is empty"]}`, string(rpcErr.Data))
}
