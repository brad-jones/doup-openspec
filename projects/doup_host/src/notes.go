package src

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// NotesLabelPrefix starts the image labels an ecosystem plugin declares its notes plugins with:
// `dev.doup.notes.<name>=<image pinned by digest>`.
const NotesLabelPrefix = "dev.doup.notes."

// UnknownNotesPluginError is returned by Ecosystem.Notes for a name the ecosystem's image doesn't declare.
type UnknownNotesPluginError struct {
	Ecosystem string
	Name      string
	// Script is set when the ecosystem is a script, which declares no notes plugins.
	Script bool
}

func (e *UnknownNotesPluginError) Error() string {
	if e.Script {
		return fmt.Sprintf("ecosystem plugin %q declares no notes plugin %q, as it is a script, which declares none",
			e.Ecosystem, e.Name)
	}
	return fmt.Sprintf("ecosystem plugin %q declares no notes plugin %q (no %s%s label on its image)",
		e.Ecosystem, e.Name, NotesLabelPrefix, e.Name)
}

// InvalidNotesPluginError is returned by Ecosystem.Notes for a label whose value isn't an image pinned by digest, nor
// a local image ID.
type InvalidNotesPluginError struct {
	Ecosystem string
	Label     string
	Value     string
	Reason    string
}

func (e *InvalidNotesPluginError) Error() string {
	return fmt.Sprintf("ecosystem plugin %q has an invalid notes plugin, %s=%s: %s",
		e.Ecosystem, e.Label, e.Value, e.Reason)
}

// notesImage is the image a notes label's value runs, & its digest, or why it can't be run: it must be a local image
// ID, or an image (a short name expanding to an official notes plugin) pinned by digest.
func notesImage(value string) (image, digest, reason string) {
	if doupsandbox.IsLocalImageID(value) {
		return value, value, ""
	}
	ref, err := doupconfig.ParsePluginRef(value, doupconfig.RoleNotes)
	switch {
	case err != nil:
		return "", "", err.Error()
	case ref.Image == nil:
		return "", "", "it isn't an image"
	case ref.Image.Digest == "":
		return "", "", "it isn't pinned by digest, eg: `<image>@sha256:...`"
	}
	return ref.Image.Repository + "@" + ref.Image.Digest, ref.Image.Digest, ""
}

// result is the outcome of work done once & shared by every caller, kept until the ecosystem is closed.
type result[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// wait waits for the result, or for ctx to end, which only stops this caller waiting.
func (r *result[T]) wait(ctx context.Context) (T, error) {
	select {
	case <-r.done:
		return r.val, r.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

// loadedNotes is a started notes plugin & how to close it.
type loadedNotes struct {
	container *NotesContainer
	close     func(context.Context) error
}

// notesPlugins are an ecosystem's notes plugins, each loaded & started once, when first asked for. The label read &
// each load run apart from their callers' contexts, so a caller giving up doesn't stop the work the others wait for,
// until the ecosystem is closed. Their results, failures too, are kept for the ecosystem's lifetime.
type notesPlugins struct {
	eco *plugin
	// readLabels reads the labels of the ecosystem's image, & start loads & starts a notes plugin. Unit tests replace
	// them.
	readLabels func(ctx context.Context, image string) (map[string]string, error)
	start      func(ctx context.Context, spec PluginSpec) (*loadedNotes, error)

	// closing is cancelled when the ecosystem is closed, which cancels every load in flight.
	closing context.Context
	cancel  context.CancelFunc
	work    sync.WaitGroup

	mu     sync.Mutex
	closed bool
	labels *result[map[string]string]
	byName map[string]*result[*loadedNotes]
}

func newNotesPlugins(eco *plugin) *notesPlugins {
	closing, cancel := context.WithCancel(context.Background())
	return &notesPlugins{
		eco: eco, readLabels: eco.h.opts.Runtime.ImageLabels, start: eco.h.startNotes,
		closing: closing, cancel: cancel, byName: map[string]*result[*loadedNotes]{},
	}
}

// startNotes loads a notes plugin, in a sandbox & session of its own, & starts its container without a workspace.
func (h *Host) startNotes(ctx context.Context, spec PluginSpec) (*loadedNotes, error) {
	p, err := h.load(ctx, spec, roleNotes)
	if err != nil {
		return nil, err
	}
	c, err := p.start(ctx, nil)
	if err != nil {
		return nil, errors.Join(err, p.close(context.WithoutCancel(ctx)))
	}
	return &loadedNotes{container: &NotesContainer{c}, close: p.close}, nil
}

// get is the notes plugin named name, started on first use.
func (n *notesPlugins) get(ctx context.Context, name string) (*NotesContainer, error) {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return nil, ErrClosed
	}
	r, ok := n.byName[name]
	if !ok {
		r = spawn(n, ctx, func(ctx context.Context) (*loadedNotes, error) { return n.load(ctx, name) })
		n.byName[name] = r
	}
	n.mu.Unlock()
	loaded, err := r.wait(ctx)
	if err != nil {
		return nil, err
	}
	return loaded.container, nil
}

// spawn does work once, apart from ctx's cancellation but within the ecosystem's life, keeping its result. n.mu is
// held.
func spawn[T any](n *notesPlugins, ctx context.Context, work func(context.Context) (T, error)) *result[T] {
	r := &result[T]{done: make(chan struct{})}
	n.work.Go(func() {
		defer close(r.done)
		ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		defer cancel()
		defer context.AfterFunc(n.closing, cancel)()
		r.val, r.err = work(ctx)
	})
	return r
}

// load reads the ecosystem's labels, once, & loads & starts the notes plugin its `dev.doup.notes.<name>` declares.
func (n *notesPlugins) load(ctx context.Context, name string) (*loadedNotes, error) {
	n.mu.Lock()
	if n.labels == nil {
		image := n.eco.spec.Image
		n.labels = spawn(n, ctx, func(ctx context.Context) (map[string]string, error) {
			return n.readLabels(ctx, image)
		})
	}
	labels := n.labels
	n.mu.Unlock()
	all, err := labels.wait(ctx)
	if err != nil {
		return nil, fmt.Errorf("doup host: reading the notes plugins of ecosystem plugin %q: %w", n.eco.spec.Name, err)
	}

	label := NotesLabelPrefix + name
	value, ok := all[label]
	if !ok {
		return nil, &UnknownNotesPluginError{Ecosystem: n.eco.spec.Name, Name: name}
	}
	image, digest, reason := notesImage(strings.TrimSpace(value))
	if reason != "" {
		return nil, &InvalidNotesPluginError{Ecosystem: n.eco.spec.Name, Label: label, Value: value, Reason: reason}
	}
	return n.start(ctx, PluginSpec{
		Name: n.eco.spec.Name + "/" + name, Image: image, Digest: digest, With: n.eco.spec.With,
		Network: n.eco.spec.Network,
	})
}

// close cancels the loads in flight, waits for them, & closes every notes plugin they started. Later calls fail with
// ErrClosed.
func (n *notesPlugins) close(ctx context.Context) error {
	n.mu.Lock()
	n.closed = true
	n.mu.Unlock()
	n.cancel()
	n.work.Wait()

	var errs []error
	for _, r := range n.byName {
		if r.err == nil && r.val != nil {
			errs = append(errs, r.val.close(ctx))
		}
	}
	return errors.Join(errs...)
}
