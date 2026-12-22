package src

import (
	"cmp"
	"path"
	"slices"
	"strings"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

// PlatformInfo is an official platform plugin, & the hosts whose repos it is detected for.
type PlatformInfo struct {
	// Name is the plugin's short name, eg: `github`.
	Name string
	// Label is what it's called to humans, eg: `GitHub`.
	Label string
	// Hosts are the lowercase hosts of origins it is detected for. A self hosted instance is never assumed to be any
	// platform.
	Hosts []string
}

// Platforms are the official platform plugins. A new one is a new entry here, & an InitPlatform implementation.
var Platforms = []PlatformInfo{
	{Name: "github", Label: "GitHub", Hosts: []string{githubHost}},
}

// EcosystemInfo is an official ecosystem plugin, & the manifests that give away a repo uses its ecosystem.
type EcosystemInfo struct {
	// Name is the plugin's short name, eg: `go`.
	Name string
	// Label is what it's called to humans, eg: `Go`.
	Label string
	// Manifests are the base names of the files whose presence anywhere in a repo suggests it, eg: `go.mod`.
	Manifests []string
}

// Ecosystems are the official ecosystem plugins. A new one is a new entry here.
var Ecosystems = []EcosystemInfo{
	{Name: "go", Label: "Go", Manifests: []string{"go.mod", "go.work"}},
	{Name: "cargo", Label: "Cargo", Manifests: []string{"Cargo.toml"}},
}

// DetectedEcosystem is an ecosystem found in a repo, & the manifests that gave it away.
type DetectedEcosystem struct {
	Info EcosystemInfo
	// Manifests are relative to the repo's root, with `/`, shallowest first, then by path.
	Manifests []string
}

// DetectPlatform is the official platform whose hosts include location's host, ignoring case, nil for none or a nil
// location (eg: no origin, or a local path).
func DetectPlatform(location *doupgit.RemoteLocation) *PlatformInfo {
	if location == nil {
		return nil
	}
	for i := range Platforms {
		for _, host := range Platforms[i].Hosts {
			if strings.EqualFold(host, location.Host) {
				return &Platforms[i]
			}
		}
	}
	return nil
}

// DetectEcosystems are the official ecosystems with a manifest among files (relative to the root, with `/`, eg:
// from doupgit.ListFiles), in catalog order.
func DetectEcosystems(files []string) []DetectedEcosystem {
	var detected []DetectedEcosystem
	for _, info := range Ecosystems {
		var manifests []string
		for _, file := range files {
			if slices.Contains(info.Manifests, path.Base(file)) {
				manifests = append(manifests, file)
			}
		}
		if len(manifests) == 0 {
			continue
		}
		slices.SortFunc(manifests, func(a, b string) int {
			return cmp.Or(cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")), cmp.Compare(a, b))
		})
		detected = append(detected, DetectedEcosystem{Info: info, Manifests: manifests})
	}
	return detected
}

// findPlatform is the official platform named name.
func findPlatform(name string) (PlatformInfo, bool) {
	i := slices.IndexFunc(Platforms, func(info PlatformInfo) bool { return info.Name == name })
	if i < 0 {
		return PlatformInfo{}, false
	}
	return Platforms[i], true
}

// findEcosystem is the official ecosystem named name.
func findEcosystem(name string) (EcosystemInfo, bool) {
	i := slices.IndexFunc(Ecosystems, func(info EcosystemInfo) bool { return info.Name == name })
	if i < 0 {
		return EcosystemInfo{}, false
	}
	return Ecosystems[i], true
}
