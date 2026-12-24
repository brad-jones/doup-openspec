package src

import (
	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
)

// doupEcosystemName is the name of the ecosystem plugin doup adds to every repo, see implicitDoupEcosystem.
const doupEcosystemName = doupconfig.ImplicitEcosystemName

// implicitDoupEcosystem is the `doup` ecosystem plugin doup adds to a repo's plugins, which keeps the plugin pins of
// the repo config & lock file up to date. It is `doup:<version>` with doup's own version, & nil when version isn't a
// release (a development build adds nothing, as its tag can't be locked) or a listed plugin already has the name
// `doup`, which then wins.
func implicitDoupEcosystem(version string, listed []*doupconfig.DoupRepoPlugin) *doupconfig.DoupRepoPlugin {
	if !IsRelease(version) {
		return nil
	}
	for _, plugin := range listed {
		if plugin.Name() == doupEcosystemName {
			return nil
		}
	}
	return &doupconfig.DoupRepoPlugin{Use: doupEcosystemName + ":" + version}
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
