package src

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/brad-jones/doup-openspec/projects/doup_openrpc/gen/metaschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEmbeddedMetaSchemaIsFresh(t *testing.T) {
	source, err := os.ReadFile("../spec.schema.json")
	require.NoError(t, err)
	assert.True(t, bytes.Equal(source, metaschema.JSON),
		"gen/metaschema/spec.schema.json differs from spec.schema.json, run `task generate:doup_openrpc`")
}

func fixtures(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", dir, "*"))
	require.NoError(t, err)
	require.NotEmpty(t, files, "no fixtures in %s", dir)
	return files
}

func TestValidFixturesLoad(t *testing.T) {
	for _, dir := range []string{"examples", "testdata/valid"} {
		for _, file := range fixtures(t, dir) {
			t.Run(file, func(t *testing.T) {
				_, err := Load(file)
				assert.NoError(t, err)
			})
		}
	}
}

var expectLine = regexp.MustCompile(`^# expect: ?(.*)$`)

// TestInvalidFixturesFail checks every invalid & unchecked fixture fails with a problem at or under the JSON pointer
// on its first line. `# keyword:` lines are Ajv's, & ignored here.
func TestInvalidFixturesFail(t *testing.T) {
	for _, dir := range []string{"testdata/invalid", "testdata/unchecked"} {
		for _, file := range fixtures(t, dir) {
			t.Run(file, func(t *testing.T) {
				data, err := os.ReadFile(file)
				require.NoError(t, err)
				firstLine, _, _ := strings.Cut(string(data), "\n")
				m := expectLine.FindStringSubmatch(firstLine)
				require.NotNil(t, m, "the first line must be `# expect: <JSON pointer>`")
				expected := strings.TrimSpace(m[1])

				_, err = Load(file)
				var invalid *InvalidDocumentError
				require.True(t, errors.As(err, &invalid), "expected an *InvalidDocumentError, got %v", err)
				found := false
				for _, p := range invalid.Problems {
					if p.Pointer == expected || strings.HasPrefix(p.Pointer, expected+"/") {
						found = true
					}
				}
				assert.True(t, found, "no problem at or under %q in:\n%v", expected, err)
			})
		}
	}
}
