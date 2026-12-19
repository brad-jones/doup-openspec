package src

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	digest256 = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	digest512 = "sha512:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" +
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	bunImage = "ghcr.io/brad-jones/doup-openspec/ecosystem-bun"
)

func parseRef(t *testing.T, use string, role PluginRole) PluginRef {
	t.Helper()
	ref, err := ParsePluginRef(use, role)
	require.NoError(t, err, use)
	return ref
}

func TestKindsOfPluginReference(t *testing.T) {
	script := parseRef(t, "./.doup/ecosystems/apm.ts", RoleEcosystem)
	assert.Nil(t, script.Image)
	assert.Equal(t, &ScriptRef{Path: "./.doup/ecosystems/apm.ts", Language: LanguageTypeScript}, script.Script)

	image := parseRef(t, "ghcr.io/acme/doup-npm", RoleEcosystem)
	assert.Nil(t, image.Script)
	assert.Equal(t, &ImageRef{Repository: "ghcr.io/acme/doup-npm", Tag: "latest", DefaultTag: true}, image.Image)

	for _, use := range []string{"Not An Image!", "", "UPPER", "a b", "-x", "9lives", "foo/", "/foo", "foo//bar", "foo/Bar"} {
		_, err := ParsePluginRef(use, RoleEcosystem)
		var refErr *InvalidPluginRefError
		require.ErrorAs(t, err, &refErr, use)
		assert.Equal(t, use, refErr.Use)
		assert.NotEmpty(t, refErr.Reason)
		assert.Contains(t, err.Error(), use)
	}

	_, err := ParsePluginRef("bun", "nope")
	assert.Error(t, err)
}

func TestShortNamesExpandToTheOfficialNamespace(t *testing.T) {
	ref := parseRef(t, "bun", RoleEcosystem)
	assert.Equal(t, &ImageRef{Repository: bunImage, Official: true, Tag: "latest", DefaultTag: true}, ref.Image)

	ref = parseRef(t, "github@^1", RolePlatform)
	assert.Equal(t, "ghcr.io/brad-jones/doup-openspec/platform-github", ref.Image.Repository)
	assert.True(t, ref.Image.Official)
	assert.Empty(t, ref.Image.Tag)
	assert.Equal(t, "^1", ref.Image.Range.String())

	assert.Equal(t, "1.2.3", parseRef(t, "bun:1.2.3", RoleEcosystem).Image.Tag)
	assert.Equal(t, "regex-replace", parseRef(t, "regex-replace", RoleEcosystem).Name())

	assert.True(t, parseRef(t, "ghcr.io/brad-jones/doup-openspec/ecosystem-npm:1", RoleEcosystem).Image.Official)
	assert.False(t, parseRef(t, "ghcr.io/acme/doup-openspec/ecosystem-npm", RoleEcosystem).Image.Official)
}

func TestExactTagsUseAColon(t *testing.T) {
	assert.Equal(t, "1.2.3", parseRef(t, "ghcr.io/acme/foo:1.2.3", RoleEcosystem).Image.Tag)
	assert.Equal(t, "latest", parseRef(t, "ghcr.io/acme/foo", RoleEcosystem).Image.Tag)
	assert.Equal(t, "v1.2.3-rc_1", parseRef(t, "ghcr.io/acme/foo:v1.2.3-rc_1", RoleEcosystem).Image.Tag)

	registryPort := parseRef(t, "localhost:5000/foo", RoleEcosystem)
	assert.Equal(t, &ImageRef{Repository: "localhost:5000/foo", Tag: "latest", DefaultTag: true}, registryPort.Image)
	assert.Equal(t, "2", parseRef(t, "localhost:5000/foo:2", RoleEcosystem).Image.Tag)

	_, err := ParsePluginRef("ghcr.io/acme/foo:^1.2.3", RoleEcosystem)
	var refErr *InvalidPluginRefError
	require.ErrorAs(t, err, &refErr)
	assert.Contains(t, refErr.Reason, `"^1.2.3" is not a valid tag`)
	assert.Contains(t, refErr.Reason, "`@`")

	for _, use := range []string{"ghcr.io/acme/foo:", "ghcr.io/acme/foo:-x", "ghcr.io/acme/foo:" + string(make([]byte, 129))} {
		_, err := ParsePluginRef(use, RoleEcosystem)
		assert.Error(t, err, use)
	}
}

func TestDefaultTagIsOnlySetWhenNoVersionIsGiven(t *testing.T) {
	for _, use := range []string{"go", "ghcr.io/acme/foo", "localhost:5000/foo"} {
		assert.True(t, parseRef(t, use, RoleEcosystem).Image.DefaultTag, use)
	}
	for _, use := range []string{"go:latest", "go@latest", "go@^0.1", "go:1.0.0", "go@" + digest256} {
		assert.False(t, parseRef(t, use, RoleEcosystem).Image.DefaultTag, use)
	}
}

func TestDigestsPinAnImage(t *testing.T) {
	ref := parseRef(t, "ghcr.io/acme/foo:1.2.3@"+digest256, RoleEcosystem)
	assert.Equal(t, &ImageRef{Repository: "ghcr.io/acme/foo", Tag: "1.2.3", Digest: digest256}, ref.Image)
	assert.True(t, ref.Image.Pinned())
	assert.False(t, ref.Lockable())

	ref = parseRef(t, "ghcr.io/acme/foo@"+digest512, RoleEcosystem)
	assert.Equal(t, &ImageRef{Repository: "ghcr.io/acme/foo", Digest: digest512}, ref.Image)

	assert.Equal(t, digest256, parseRef(t, "bun@"+digest256, RoleEcosystem).Image.Digest)

	for _, digest := range []string{"sha256:abc", "sha256:" + digest256[7:] + "0", "md5:abc", "sha256:" + digest256[7:63] + "G"} {
		_, err := ParsePluginRef("ghcr.io/acme/foo@"+digest, RoleEcosystem)
		assert.Error(t, err, digest)
	}
}

func TestVersionRangesUseAnAt(t *testing.T) {
	ref := parseRef(t, "ghcr.io/acme/foo@^1.2.3", RoleEcosystem)
	assert.Equal(t, "ghcr.io/acme/foo", ref.Image.Repository)
	assert.Equal(t, "^1.2.3", ref.Image.Range.String())
	assert.Empty(t, ref.Image.Tag)
	assert.True(t, ref.Lockable())

	assert.Equal(t, parseRef(t, "foo/bar:1.2.3", RoleEcosystem).Image, parseRef(t, "foo/bar@1.2.3", RoleEcosystem).Image)

	for _, text := range []string{"~1.2.3", "1.x", "1.2", ">=1 <2", "^1 || ^2", "*", "1.2.3 - 2.3.4"} {
		ref := parseRef(t, "foo/bar@"+text, RoleEcosystem)
		require.NotNil(t, ref.Image.Range, text)
		assert.Empty(t, ref.Image.Tag, text)
	}
	assert.Equal(t, ">=1 <2", parseRef(t, "foo/bar@>=1   <2", RoleEcosystem).Image.Range.String())

	for _, tag := range []string{"latest", "v1.2.3", "stable_2"} {
		ref := parseRef(t, "foo/bar@"+tag, RoleEcosystem)
		assert.Equal(t, tag, ref.Image.Tag)
		assert.Nil(t, ref.Image.Range)
	}

	_, err := ParsePluginRef("foo/bar:1.0@^1", RoleEcosystem)
	var refErr *InvalidPluginRefError
	require.ErrorAs(t, err, &refErr)
	assert.Contains(t, refErr.Reason, "both a tag")
	assert.Contains(t, refErr.Reason, "a version")

	for _, use := range []string{"foo/bar@^1@^2", "foo/bar@", "foo/bar@^1:x", "foo/bar@not a range!"} {
		_, err := ParsePluginRef(use, RoleEcosystem)
		assert.Error(t, err, use)
	}
}

func TestScriptPlugins(t *testing.T) {
	for use, language := range map[string]ScriptLanguage{
		"./a.ts": LanguageTypeScript, "./a.mts": LanguageTypeScript, "../b/a.js": LanguageTypeScript,
		"./a.mjs": LanguageTypeScript, "./.doup/ecosystems/custom.py": LanguagePython, "./A.PY": LanguagePython,
	} {
		ref := parseRef(t, use, RoleEcosystem)
		assert.Equal(t, &ScriptRef{Path: use, Language: language}, ref.Script, use)
		assert.False(t, ref.Lockable())
	}

	for use, ext := range map[string]string{"./plugin.rb": ".rb", "./plugin": "", "./.ts": "", "./a.d/plugin": ""} {
		_, err := ParsePluginRef(use, RoleEcosystem)
		var unsupported *UnsupportedScriptError
		require.ErrorAs(t, err, &unsupported, use)
		assert.Equal(t, ext, unsupported.Ext)
	}
	_, err := ParsePluginRef("./plugin.rb", RoleEcosystem)
	assert.Contains(t, err.Error(), `".rb" scripts`)
}

func TestPluginNames(t *testing.T) {
	for use, name := range map[string]string{
		"bun":                                  "bun",
		"bun@^1":                               "bun",
		bunImage + ":1.2.3":                    "bun",
		"ghcr.io/acme/doup-npm:1.0.0":          "acme-doup-npm",
		"./.doup/ecosystems/apm.ts":            "apm",
		"../scripts/my.plugin.py":              "my.plugin",
		"foo/bar":                              "foo-bar",
		"localhost:5000/foo":                   "foo",
		"docker.io/library/foo":                "library-foo",
		"ghcr.io/brad-jones/doup-openspec/x/y": "x-y",
	} {
		assert.Equal(t, name, parseRef(t, use, RoleEcosystem).Name(), use)
	}
	assert.Equal(t, "github", parseRef(t, "github", RolePlatform).Name())
}

func TestImageRefString(t *testing.T) {
	for use, want := range map[string]string{
		"bun":                        bunImage + ":latest",
		"foo/bar@>=1   <2":           "foo/bar@>=1 <2",
		"foo/bar:1.2.3@" + digest256: "foo/bar:1.2.3@" + digest256,
	} {
		assert.Equal(t, want, parseRef(t, use, RoleEcosystem).Image.String(), use)
	}
}

func TestParseProxyRef(t *testing.T) {
	official := proxyRef(t, "")
	assert.Equal(t, OfficialProxyRepository, official.Image.Repository)
	assert.True(t, official.Image.Official)
	assert.Equal(t, "latest", official.Image.Tag)
	assert.Equal(t, "proxy", official.Name())

	assert.Equal(t, "^1", proxyRef(t, "ghcr.io/acme/proxy@^1").Image.Range.String())
	assert.Equal(t, "9", proxyRef(t, "ghcr.io/acme/proxy:9").Image.Tag)
	assert.True(t, proxyRef(t, "ghcr.io/acme/proxy@"+digestOf("a")).Image.Pinned())

	for _, image := range []string{"proxy", "proxy:1", "./proxy.ts", "ghcr.io/acme/proxy@"} {
		_, err := ParseProxyRef(image)
		var invalid *InvalidPluginRefError
		assert.ErrorAs(t, err, &invalid, image)
	}
}
