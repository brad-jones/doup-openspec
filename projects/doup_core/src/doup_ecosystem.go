package src

import (
	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
)

// doupEcosystemName is the name of the ecosystem plugin doup adds to every repo, see implicitDoupEcosystem.
const doupEcosystemName = "doup"

// implicitDoupEcosystem is the `doup` ecosystem plugin doup adds to a repo's plugins, which keeps the plugin pins of
// the repo config & lock file up to date. It is `doup:<version>` with doup's own version, & nil when version isn't a
// release (a development build adds nothing, as its tag can't be locked) or a listed plugin already has the name
// `doup`, which then wins.
func implicitDoupEcosystem(version string, listed []*doupconfig.DoupRepoPlugin) *doupconfig.DoupRepoPlugin {
	if !IsRelease(version) || listsDoup(listed) {
		return nil
	}
	return &doupconfig.DoupRepoPlugin{Use: doupEcosystemName + ":" + version}
}

// listsDoup reports whether a listed plugin has the name `doup`, by its `id` or its `use`, which then wins over the
// implicit `doup` ecosystem.
func listsDoup(listed []*doupconfig.DoupRepoPlugin) bool {
	for _, plugin := range listed {
		if plugin.Name() == doupEcosystemName {
			return true
		}
	}
	return false
}

// keptDoupRefs are the references locking keeps in lock for the implicit `doup` ecosystem when version isn't a
// release: one `doup:<tag>` for each exact-tag entry (ie: without a requirement) of its image. A development build
// adds no implicit ecosystem, as it can't tell which doup the repo runs, but it mustn't prune the entries a release
// locked either. Nothing is kept for a release, which locks its own, or when a listed plugin named `doup` wins.
func keptDoupRefs(
	lock *doupconfig.DoupLockFile, version string, listed []*doupconfig.DoupRepoPlugin,
) []doupconfig.PluginRef {
	if IsRelease(version) || listsDoup(listed) {
		return nil
	}
	image := (&doupconfig.DoupRepoPlugin{Use: doupEcosystemName}).Reference().Image.Repository
	var refs []doupconfig.PluginRef
	for _, locked := range lock.Images() {
		if locked.Name != image {
			continue
		}
		for _, entry := range locked.Versions {
			if entry.Requirement == "" {
				refs = append(refs, (&doupconfig.DoupRepoPlugin{Use: doupEcosystemName + ":" + entry.Tag}).Reference())
			}
		}
	}
	return refs
}

// pluginsWithDoup are the plugins a config lists, followed by the implicit `doup` ecosystem when there is one. Only
// the listed plugins point into config, so nothing changes it, or what is saved.
func pluginsWithDoup(config *doupconfig.DoupRepoConfigFile, version string) []*doupconfig.DoupRepoPlugin {
	plugins := config.Plugins()
	if implicit := implicitDoupEcosystem(version, plugins); implicit != nil {
		plugins = append(plugins, implicit)
	}
	return plugins
}
