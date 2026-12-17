package src

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestManagedBy(t *testing.T) {
	cases := map[string]string{
		"/home/me/go/bin/doup":                                    "go install",
		`C:\Users\me\go\bin\doup.exe`:                             "go install",
		"/home/me/.pixi/bin/doup":                                 "pixi",
		"/home/me/project/.pixi/envs/default/bin/doup":            "pixi",
		"/opt/homebrew/bin/doup":                                  "Homebrew",
		"/usr/local/Cellar/doup/0.1.2/bin/doup":                   "Homebrew",
		"/home/linuxbrew/.linuxbrew/bin/doup":                     "Homebrew",
		"/nix/store/abc123-doup-0.1.2/bin/doup":                   "Nix",
		`C:\Users\me\scoop\apps\doup\current\doup.exe`:            "Scoop",
		"/home/me/.local/share/mise/installs/doup/0.1.2/bin/doup": "mise",
		"/home/me/.local/share/aquaproj-aqua/pkgs/doup":           "aqua",
		"/home/me/.local/bin/doup":                                "",
		"/usr/local/bin/doup":                                     "",
		`C:\Users\me\bin\doup.exe`:                                "",
	}
	for path, want := range cases {
		t.Run(path, func(t *testing.T) {
			assert.Equal(t, want, ManagedBy(path))
		})
	}
}
