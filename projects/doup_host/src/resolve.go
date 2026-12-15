package src

import (
	"log/slog"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
)

// PluginSpec is everything the host needs to load a plugin: Resolve builds it from a repo config's plugin & its lock
// file, but it may be built by hand, eg: to run a local image in tests. Only Resolve enforces locking.
type PluginSpec struct {
	// Name is the plugin's short name, used in logs, errors & its proxy session's ID.
	Name string
	// Image is what its containers run, eg: `ghcr.io/acme/doup-npm@sha256:...`.
	Image string
	// With is its config: snake_case keys & scalar values, the shared config merged in, with `${secret:NAME}`
	// references unresolved. It is never logged.
	With map[string]any
	// Network is where it may reach, nil for the default: every public destination.
	Network *doupconfig.PluginNetwork
}

// LogValue leaves With out, as a plugin's config is never logged.
func (s PluginSpec) LogValue() slog.Value {
	return slog.GroupValue(slog.String("name", s.Name), slog.String("image", s.Image),
		slog.String("with", "<redacted>"))
}

// Resolve turns a repo config's plugin into the image its containers run, pinned by digest. A plugin pinned to a digest
// runs as is. Any other image runs the digest its lock file entry records, & fails with a *NotLockedError without one
// (or without a lock file). A script plugin fails with an *UnsupportedPluginError.
func Resolve(plugin *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile) (PluginSpec, error) {
	ref := plugin.Reference()
	name := plugin.Name()
	switch {
	case ref.Script != nil:
		return PluginSpec{}, &UnsupportedPluginError{
			Plugin: name, Use: plugin.Use, Reason: "script plugins are not supported yet",
		}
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
		Name: name, Image: ref.Image.Repository + "@" + digest, With: plugin.With, Network: plugin.Network,
	}, nil
}
