package src

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const notesDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestNotesImage(t *testing.T) {
	localID := "sha256:" + strings.Repeat("ab", 32)
	for value, want := range map[string]string{
		localID: localID,
		"ghcr.io/acme/notes-github@" + notesDigest:       "ghcr.io/acme/notes-github@" + notesDigest,
		"ghcr.io/acme/notes-github:1.2.3@" + notesDigest: "ghcr.io/acme/notes-github@" + notesDigest,
		"github@" + notesDigest:                          doupconfig.OfficialNamespace + "/notes-github@" + notesDigest,
	} {
		image, digest, reason := notesImage(value)
		assert.Empty(t, reason, value)
		assert.Equal(t, want, image, value)
		assert.True(t, strings.HasSuffix(image, digest), value)
	}
	for _, value := range []string{
		"ghcr.io/acme/notes-github:1.2.3", "ghcr.io/acme/notes-github@^1", "github", "./notes.ts", "Not An Image!", "",
	} {
		_, _, reason := notesImage(value)
		assert.NotEmpty(t, reason, value)
	}
}

// fakeNotes drives a notesPlugins without a runtime: labels are the ecosystem image's, & start records each spec.
type fakeNotes struct {
	labels    map[string]string
	labelsErr error
	reads     atomic.Int32

	mu      sync.Mutex
	specs   []PluginSpec
	closed  []string
	startFn func(ctx context.Context, spec PluginSpec) error
}

func newTestNotes(t *testing.T, f *fakeNotes) *notesPlugins {
	t.Helper()
	return newTestNotesOf(t, f, &plugin{spec: PluginSpec{
		Name: "go", Image: "ghcr.io/acme/eco@" + notesDigest, With: map[string]any{"github_token": "${secret:gh}"},
		Network: &doupconfig.PluginNetwork{},
	}})
}

func newTestNotesOf(t *testing.T, f *fakeNotes, eco *plugin) *notesPlugins {
	t.Helper()
	closing, cancel := context.WithCancel(context.Background())
	n := &notesPlugins{
		eco: eco, closing: closing, cancel: cancel, byName: map[string]*result[*loadedNotes]{},
		readLabels: func(context.Context, string) (map[string]string, error) {
			f.reads.Add(1)
			return f.labels, f.labelsErr
		},
		start: func(ctx context.Context, spec PluginSpec) (*loadedNotes, error) {
			f.mu.Lock()
			f.specs = append(f.specs, spec)
			fn := f.startFn
			f.mu.Unlock()
			if fn != nil {
				if err := fn(ctx, spec); err != nil {
					return nil, err
				}
			}
			return &loadedNotes{container: &NotesContainer{}, close: func(context.Context) error {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.closed = append(f.closed, spec.Name)
				return nil
			}}, nil
		},
	}
	t.Cleanup(func() { _ = n.close(context.Background()) })
	return n
}

func (f *fakeNotes) started() []PluginSpec {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]PluginSpec(nil), f.specs...)
}

// Scenarios: "Declared by digest", "Same config" (the ecosystem's with & network, named `<ecosystem>/<name>`), &
// "Shared container".
func TestNotesAreStartedOnceWithTheEcosystemsConfig(t *testing.T) {
	f := &fakeNotes{labels: map[string]string{NotesLabelPrefix + "github": "ghcr.io/acme/notes-github@" + notesDigest}}
	n := newTestNotes(t, f)

	var wg sync.WaitGroup
	got := make([]*NotesContainer, 2)
	for i := range got {
		wg.Go(func() {
			c, err := n.get(t.Context(), "github")
			assert.NoError(t, err)
			got[i] = c
		})
	}
	wg.Wait()
	require.Len(t, f.started(), 1)
	assert.Same(t, got[0], got[1])
	assert.Equal(t, PluginSpec{
		Name: "go/github", Image: "ghcr.io/acme/notes-github@" + notesDigest, Digest: notesDigest,
		With: n.eco.spec.With, Network: n.eco.spec.Network,
	}, f.started()[0])
}

// Scenarios: "Not declared" & "Not pinned": nothing is started. The labels are read once for both.
func TestUnknownAndInvalidNotesPlugins(t *testing.T) {
	f := &fakeNotes{labels: map[string]string{NotesLabelPrefix + "github": "ghcr.io/acme/notes-github:1.2.3"}}
	n := newTestNotes(t, f)

	_, err := n.get(t.Context(), "gitlab")
	var unknown *UnknownNotesPluginError
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, UnknownNotesPluginError{Ecosystem: "go", Name: "gitlab"}, *unknown)
	assert.ErrorContains(t, err, `"go"`)
	assert.ErrorContains(t, err, `"gitlab"`)

	_, err = n.get(t.Context(), "github")
	var invalid *InvalidNotesPluginError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "go", invalid.Ecosystem)
	assert.Equal(t, "dev.doup.notes.github", invalid.Label)
	assert.ErrorContains(t, err, "dev.doup.notes.github")

	assert.Empty(t, f.started())
	assert.Equal(t, int32(1), f.reads.Load())
}

// Scenario: "Failed load is kept": neither the labels nor the load are tried again.
func TestFailuresAreKept(t *testing.T) {
	f := &fakeNotes{labels: map[string]string{NotesLabelPrefix + "github": "github@" + notesDigest}}
	f.startFn = func(context.Context, PluginSpec) error { return errors.New("image pull failed") }
	n := newTestNotes(t, f)
	for range 2 {
		_, err := n.get(t.Context(), "github")
		assert.ErrorContains(t, err, "image pull failed")
	}
	assert.Len(t, f.started(), 1)

	f2 := &fakeNotes{labelsErr: errors.New("inspect failed")}
	n2 := newTestNotes(t, f2)
	for _, name := range []string{"github", "gitlab"} {
		_, err := n2.get(t.Context(), name)
		assert.ErrorContains(t, err, "inspect failed")
	}
	assert.Equal(t, int32(1), f2.reads.Load())
}

// Scenario: "First caller gives up": the load carries on for the second caller.
func TestACancelledCallerDoesNotStopASharedLoad(t *testing.T) {
	release := make(chan struct{})
	f := &fakeNotes{labels: map[string]string{NotesLabelPrefix + "github": "github@" + notesDigest}}
	f.startFn = func(ctx context.Context, _ PluginSpec) error {
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	n := newTestNotes(t, f)

	first, cancel := context.WithCancel(t.Context())
	firstErr := make(chan error, 1)
	go func() {
		_, err := n.get(first, "github")
		firstErr <- err
	}()
	require.Eventually(t, func() bool { return len(f.started()) == 1 }, 5*time.Second, time.Millisecond)
	cancel()
	assert.ErrorIs(t, <-firstErr, context.Canceled)

	second := make(chan error, 1)
	go func() {
		_, err := n.get(t.Context(), "github")
		second <- err
	}()
	close(release)
	assert.NoError(t, <-second)
	assert.Len(t, f.started(), 1)
}

// Scenario: "Closed with its ecosystem": a load in flight is cancelled & waited for, a plugin it started anyway is
// closed, & later calls fail as closed.
func TestClosingDuringALoadLeavesNothingLoaded(t *testing.T) {
	f := &fakeNotes{labels: map[string]string{
		NotesLabelPrefix + "github": "github@" + notesDigest, NotesLabelPrefix + "slow": "slow@" + notesDigest,
	}}
	f.startFn = func(ctx context.Context, spec PluginSpec) error {
		if spec.Name == "go/slow" {
			<-ctx.Done() // Finishes loading anyway, once cancelled.
		}
		return nil
	}
	n := newTestNotes(t, f)
	_, err := n.get(t.Context(), "github")
	require.NoError(t, err)

	slow := make(chan error, 1)
	go func() {
		_, err := n.get(t.Context(), "slow")
		slow <- err
	}()
	require.Eventually(t, func() bool { return len(f.started()) == 2 }, 5*time.Second, time.Millisecond)

	require.NoError(t, n.close(t.Context()))
	assert.NoError(t, <-slow, "the load finished, then its plugin was closed")
	f.mu.Lock()
	assert.ElementsMatch(t, []string{"go/github", "go/slow"}, f.closed)
	f.mu.Unlock()

	_, err = n.get(t.Context(), "github")
	assert.ErrorIs(t, err, ErrClosed)
}

// Scenario: "Close the host": closing the host closes each ecosystem's notes plugins like closing the ecosystem does,
// cancelling & waiting for a load in flight, so nothing runs on after it & later calls fail as closed.
func TestClosingTheHostClosesNotesPlugins(t *testing.T) {
	h := testHost(t, nil, nil)
	eco := &plugin{
		h: h, spec: PluginSpec{Name: "go", Image: "ghcr.io/acme/eco@" + notesDigest},
		net: &pluginNetwork{h: h}, containers: map[*container]struct{}{},
	}
	require.NoError(t, h.track(eco))
	f := &fakeNotes{labels: map[string]string{NotesLabelPrefix + "slow": "slow@" + notesDigest}}
	cancelled := make(chan struct{})
	f.startFn = func(ctx context.Context, _ PluginSpec) error {
		<-ctx.Done()
		close(cancelled)
		return ctx.Err()
	}
	n := newTestNotesOf(t, f, eco)
	eco.beforeClose = n.close

	loading := make(chan error, 1)
	go func() {
		_, err := n.get(t.Context(), "slow")
		loading <- err
	}()
	require.Eventually(t, func() bool { return len(f.started()) == 1 }, 5*time.Second, time.Millisecond)

	require.NoError(t, h.Close(t.Context()))
	select {
	case <-cancelled:
	default:
		t.Fatal("the host closed before the notes load was cancelled & done")
	}
	assert.ErrorIs(t, <-loading, context.Canceled)
	_, err := n.get(t.Context(), "slow")
	assert.ErrorIs(t, err, ErrClosed)
}

// Scenario: Notes asked of a script.
func TestScriptEcosystemDeclaresNoNotes(t *testing.T) {
	e := &Ecosystem{p: &plugin{spec: PluginSpec{Name: "apm", Script: &ScriptSpec{File: "apm.ts"}}}}
	_, err := e.Notes(t.Context(), "github")
	var unknown *UnknownNotesPluginError
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, "apm", unknown.Ecosystem)
	assert.Equal(t, "github", unknown.Name)
	assert.True(t, unknown.Script)
	assert.Contains(t, err.Error(), "it is a script")
}
