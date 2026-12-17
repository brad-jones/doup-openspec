package src

import "strings"

// managers maps a fragment of a lower cased, forward slashed path onto the package manager whose installs have it.
var managers = []struct{ fragment, manager string }{
	{"/go/bin/", "go install"},
	{"/.pixi/", "pixi"},
	{"/cellar/", "Homebrew"},
	{"/homebrew/", "Homebrew"},
	{"/linuxbrew/", "Homebrew"},
	{"/nix/store/", "Nix"},
	{"/scoop/", "Scoop"},
	{"/mise/installs/", "mise"},
	{"/aquaproj-aqua/", "aqua"},
}

// ManagedBy is the package manager exe looks installed by, eg "Homebrew", or "" when it looks installed by none. It's
// a heuristic on the path alone.
func ManagedBy(exe string) string {
	path := strings.ReplaceAll(strings.ToLower(exe), `\`, "/")
	for _, m := range managers {
		if strings.Contains(path, m.fragment) {
			return m.manager
		}
	}
	return ""
}
