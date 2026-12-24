package src

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
)

// PluginSpec is everything the host needs to load a plugin: Resolve builds it from a repo config's plugin & its lock
// file, but it may be built by hand, eg: to run a local image in tests. Only Resolve enforces locking.
type PluginSpec struct {
	// Name is the plugin's short name, used in logs, errors & its proxy session's ID.
	Name string
	// Image is what its containers run, eg: `ghcr.io/acme/doup-npm@sha256:...`, or a local image ID (`sha256:...`)
	// for an unlocked local image, see Host.ResolveUnlocked.
	Image string
	// Digest is the digest Image is pinned to, eg: `sha256:...`, which identifies exactly what the plugin runs.
	Digest string
	// With is its config: snake_case keys & scalar values, the shared config merged in, with `${secret:NAME}`
	// references unresolved. It is never logged.
	With map[string]any
	// Network is where it may reach, nil for the default: every public destination.
	Network *doupconfig.PluginNetwork
	// Script is set for a script plugin, whose containers run it in its language's runtime image: Image is then empty
	// until the plugin is loaded, when it becomes that image, & Digest identifies the script's content.
	Script *ScriptSpec
}

// ScriptSpec is a script plugin's script, read when it was resolved, so its containers run exactly what its Digest
// identifies, whatever happens to the file later.
type ScriptSpec struct {
	// File is the script's file name, eg: `tools.ts`, as it is written into its containers.
	File string
	// Source is the script's content.
	Source []byte
	// Language is the script's language, which picks its runtime.
	Language doupconfig.ScriptLanguage
}

// LogValue leaves With out, as a plugin's config is never logged.
func (s PluginSpec) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("name", s.Name), slog.String("image", s.Image), slog.String("digest", s.Digest),
		slog.String("with", "<redacted>"),
	}
	if s.Script != nil {
		attrs = append(attrs, slog.String("script", s.Script.File))
	}
	return slog.GroupValue(attrs...)
}

// Resolve turns a repo config's plugin into the image its containers run, pinned by digest. A plugin pinned to a digest
// runs as is. Any other image runs the digest its lock file entry records, & fails with a *NotLockedError without one
// (or without a lock file). A TypeScript script plugin is read, & identified by its content's SHA-256, & a Python one
// fails with an *UnsupportedPluginError.
func Resolve(plugin *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile) (PluginSpec, error) {
	ref := plugin.Reference()
	name := plugin.Name()
	switch {
	case ref.Script != nil:
		return resolveScript(plugin, ref.Script)
	case ref.Image == nil:
		return PluginSpec{}, &UnsupportedPluginError{Plugin: name, Use: plugin.Use, Reason: "it isn't a valid reference"}
	}

	digest := ref.Image.Digest
	if digest == "" {
		if lock == nil {
			return PluginSpec{}, &NotLockedError{Plugin: name, Use: plugin.Use}
		}
		locked, ok := lock.Find(ref)
		if !ok || locked.Digest == "" {
			return PluginSpec{}, &NotLockedError{Plugin: name, Use: plugin.Use}
		}
		digest = locked.Digest
	}
	// The tag is dropped, as the digest pins the image & the daemon would otherwise check both.
	return PluginSpec{
		Name: name, Image: ref.Image.Repository + "@" + digest, Digest: digest, With: plugin.With,
		Network: plugin.Network,
	}, nil
}

// resolveScript reads a script plugin's script, which loading its config resolved to an absolute path.
func resolveScript(plugin *doupconfig.DoupRepoPlugin, script *doupconfig.ScriptRef) (PluginSpec, error) {
	name := plugin.Name()
	if script.Language != doupconfig.LanguageTypeScript {
		return PluginSpec{}, &UnsupportedPluginError{
			Plugin: name, Use: plugin.Use, Reason: "Python script plugins are not supported yet",
		}
	}
	if !filepath.IsAbs(script.Path) {
		return PluginSpec{}, fmt.Errorf("doup host: the script %q of plugin %q isn't resolved, load its config first",
			script.Path, name)
	}
	source, err := os.ReadFile(script.Path)
	if err != nil {
		return PluginSpec{}, fmt.Errorf("doup host: reading the script %q of plugin %q: %w", script.Path, name, err)
	}
	sum := sha256.Sum256(source)
	return PluginSpec{
		Name: name, Digest: "sha256:" + hex.EncodeToString(sum[:]), With: plugin.With, Network: plugin.Network,
		// The file is named as `use` names it, not as a symlink resolves, as its extension picks how Bun loads it.
		Script: &ScriptSpec{File: path.Base(plugin.Use), Source: source, Language: script.Language},
	}, nil
}

// ResolveUnlocked is Resolve, except that a plugin with an exact tag & no lock entry runs the image the runtime
// already has under that tag, pinned to its local image ID, eg: a plugin built locally to try it out. It is never
// pulled. A range, or a tag the runtime doesn't have, still fails with Resolve's *NotLockedError.
func (h *Host) ResolveUnlocked(
	ctx context.Context, plugin *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile,
) (PluginSpec, error) {
	return resolveUnlocked(ctx, plugin, lock, h.opts.Runtime.LocalImage)
}

// localImageFunc gives the local image ID the runtime has for ref, false without one.
type localImageFunc func(ctx context.Context, ref string) (string, bool, error)

func resolveUnlocked(
	ctx context.Context, plugin *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile, localImage localImageFunc,
) (PluginSpec, error) {
	spec, err := Resolve(plugin, lock)
	var notLocked *NotLockedError
	if !errors.As(err, &notLocked) {
		return spec, err
	}
	ref := plugin.Reference()
	if ref.Image.Range != nil || ref.Image.Tag == "" {
		return PluginSpec{}, err
	}
	id, ok, lookupErr := localImage(ctx, ref.Image.Repository+":"+ref.Image.Tag)
	if lookupErr != nil {
		return PluginSpec{}, errors.Join(err, lookupErr)
	}
	if !ok {
		return PluginSpec{}, err
	}
	return PluginSpec{
		Name: plugin.Name(), Image: id, Digest: id, With: plugin.With, Network: plugin.Network,
	}, nil
}
