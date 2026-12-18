package src

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCleanLine(t *testing.T) {
	for raw, want := range map[string]string{
		"go: downloading golang.org/x/mod v0.31.0": "go: downloading golang.org/x/mod v0.31.0",
		// Progress drawn with carriage returns keeps what a terminal would show last.
		"\rgo: finding module for package x  12%\rgo: finding module for package x 100%\r": "go: finding module for package x 100%",
		"\x1b[2mgo: downloading\x1b[0m golang.org/x/term v0.49.0":                          "go: downloading golang.org/x/term v0.49.0",
		"go: found golang.org/x/mod v0.31.0\t(in golang.org/x/mod)":                        "go: found golang.org/x/mod v0.31.0  (in golang.org/x/mod)",
		"\x1b]8;;https://example.com\x07link\x1b]8;;\x07":                                  "link",
		"bell\x07 & backspace\x08":                                                         "bell & backspace",
		"   \x1b[32m  \x1b[0m ":                                                            "",
		"":                                                                                 "",
		"\r\r":                                                                             "",
	} {
		assert.Equal(t, want, cleanLine(raw), "%q", raw)
	}
}
