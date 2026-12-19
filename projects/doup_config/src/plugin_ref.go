package src

import (
	"fmt"
	"regexp"
	"strings"
)

// OfficialNamespace is where the official plugins live, an official plugin being `<OfficialNamespace>/<role>-<name>`.
// Plugins under it are Official, & a short name (eg: `bun`) expands into it.
const OfficialNamespace = "ghcr.io/brad-jones/doup-openspec"

// OfficialProxyRepository is the official proxy image, which a bot runs unless its config says otherwise.
const OfficialProxyRepository = OfficialNamespace + "/proxy"

// PluginRole is the part a plugin plays, which is known from where it sits in the repo config.
type PluginRole string

const (
	// RolePlatform is the plugin of the config's `platform`, eg: github.
	RolePlatform PluginRole = "platform"

	// RoleEcosystem is a plugin of the config's `ecosystems`, eg: bun.
	RoleEcosystem PluginRole = "ecosystem"
)

// ScriptLanguage is the language of a script plugin, chosen by the script's extension.
type ScriptLanguage string

const (
	LanguageTypeScript ScriptLanguage = "typescript"
	LanguagePython     ScriptLanguage = "python"
)

var scriptExtensions = map[string]ScriptLanguage{
	".ts":  LanguageTypeScript,
	".mts": LanguageTypeScript,
	".js":  LanguageTypeScript,
	".mjs": LanguageTypeScript,
	".py":  LanguagePython,
}

func supportedScriptExtensions() []string {
	return []string{".ts", ".mts", ".js", ".mjs", ".py"}
}

// PluginRef is what a plugin's `use` refers to: exactly one of Image or Script is set.
type PluginRef struct {
	// Use is the reference as written.
	Use string

	Image  *ImageRef
	Script *ScriptRef
}

// ImageRef is a plugin that is an OCI image.
type ImageRef struct {
	// Repository is the image without a tag or digest, with a short name already expanded, eg:
	// `ghcr.io/brad-jones/doup-openspec/ecosystem-bun`.
	Repository string

	// Official is whether the image is under OfficialNamespace.
	Official bool

	// Tag is the literal tag: `latest` by default & empty for a reference that is only a digest or a range.
	Tag string

	// DefaultTag is whether Tag is `latest` only because the reference gave no tag, digest or range, eg: `bun` but not
	// `bun:latest` or `bun@latest`.
	DefaultTag bool

	// Digest pins the image, eg: `sha256:...`. Empty when it isn't pinned.
	Digest string

	// Range is a version range after `@`, which `doup lock` resolves to a tag. Nil for an exact tag.
	Range *Range
}

// Pinned reports whether the image is pinned to a digest, & so needs no lock entry.
func (r ImageRef) Pinned() bool { return r.Digest != "" }

// String is the reference as a normalized image reference, with its range after `@`.
func (r ImageRef) String() string {
	text := r.Repository
	if r.Tag != "" {
		text += ":" + r.Tag
	}
	switch {
	case r.Digest != "":
		text += "@" + r.Digest
	case r.Range != nil:
		text += "@" + r.Range.String()
	}
	return text
}

// ScriptRef is a plugin that is a script in the repository.
type ScriptRef struct {
	// Path is the script as written in `use` when parsed with ParsePluginRef, & once the config is loaded the absolute
	// path of the script, with symlinks resolved.
	Path string

	Language ScriptLanguage
}

// Lockable reports whether the plugin is locked in `doup.lock`: an image that is not pinned to a digest.
func (r PluginRef) Lockable() bool { return r.Image != nil && !r.Image.Pinned() }

// Name is a short name for the plugin that doesn't change with its version:
//
//   - an official plugin: its short name, eg: `bun`;
//   - a script plugin: its file name without the extension, as written in `use`;
//   - any other image: its repository without the registry, with `/` turned into `-`.
func (r PluginRef) Name() string {
	if r.Script != nil {
		base := fileBase(r.Use)
		return base[:len(base)-len(extOf(base))]
	}
	if r.Image == nil {
		return ""
	}
	repository := r.Image.Repository
	if short, ok := strings.CutPrefix(repository, OfficialNamespace+"/"); ok {
		for _, role := range []PluginRole{RolePlatform, RoleEcosystem} {
			if name, ok := strings.CutPrefix(short, string(role)+"-"); ok && name != "" {
				short = name
				break
			}
		}
		return strings.ReplaceAll(short, "/", "-")
	}
	if first, rest, ok := strings.Cut(repository, "/"); ok && isRegistry(first) {
		repository = rest
	}
	return strings.ReplaceAll(repository, "/", "-")
}

// fileBase is the last element of path, splitting on both separators so Windows style paths work on any host OS.
func fileBase(path string) string {
	return path[strings.LastIndexAny(path, `/\`)+1:]
}

// extOf is the extension of a file name including its `.`, empty when there is none. A leading `.` is not one.
func extOf(name string) string {
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		return name[i:]
	}
	return ""
}

var (
	tagPattern        = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
	digestPattern     = regexp.MustCompile(`^(sha256:[a-f0-9]{64}|sha512:[a-f0-9]{128})$`)
	shortNamePattern  = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	registryPattern   = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]+)?$`)
	repoPartPattern   = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$`)
	versionTagPattern = regexp.MustCompile(`^[vV][0-9]`)
)

// isRegistry reports whether the first component of an image name is a registry host, as Docker decides it.
func isRegistry(component string) bool {
	return strings.ContainsAny(component, ".:") || component == "localhost"
}

// ParsePluginRef parses the `use` of a plugin in the given role. It is purely syntactic: a script is not looked for,
// see DoupRepoConfigFile for that. A `use` is one of:
//
//   - a script, if it starts with `./` or `../`;
//   - the short name of an official plugin, if its name has no `/`, eg: `bun`;
//   - an OCI image reference otherwise.
//
// An image reference may be followed by `:tag`, by `@digest` (`sha256:...`), by both, or by `@version`: an exact semver
// version is the tag of that name, an npm style range is a Range & any other valid tag is that tag. A `:` always means
// a
// tag, never a range.
func ParsePluginRef(use string, role PluginRole) (PluginRef, error) {
	fail := func(reason string) (PluginRef, error) {
		return PluginRef{}, &InvalidPluginRefError{Use: use, Reason: reason}
	}
	if use == "" {
		return fail("it must not be empty")
	}

	if strings.HasPrefix(use, "./") || strings.HasPrefix(use, "../") {
		ext := strings.ToLower(extOf(fileBase(use)))
		language, ok := scriptExtensions[ext]
		if !ok {
			return PluginRef{}, &UnsupportedScriptError{Use: use, Ext: ext}
		}
		return PluginRef{Use: use, Script: &ScriptRef{Path: use, Language: language}}, nil
	}

	if role != RolePlatform && role != RoleEcosystem {
		return fail(fmt.Sprintf("%q is not a plugin role", role))
	}

	name, version, hasVersion := strings.Cut(use, "@")
	if strings.Contains(version, "@") {
		return fail("it has more than one `@`")
	}
	image := ImageRef{}
	if i := strings.LastIndexByte(name, ':'); i >= 0 && !strings.Contains(name[i:], "/") {
		image.Tag, name = name[i+1:], name[:i]
		if !tagPattern.MatchString(image.Tag) {
			return fail(fmt.Sprintf("%q is not a valid tag, a version range must follow `@` rather than `:`", image.Tag))
		}
	}

	if !strings.Contains(name, "/") {
		if !shortNamePattern.MatchString(name) {
			return fail("it is not a valid image name, or the short name of an official plugin")
		}
		image.Repository, image.Official = OfficialNamespace+"/"+string(role)+"-"+name, true
	} else {
		if reason := invalidRepository(name); reason != "" {
			return fail(reason)
		}
		image.Repository = name
		image.Official = strings.HasPrefix(name, OfficialNamespace+"/")
	}

	switch {
	case !hasVersion:
	case version == "":
		return fail("it has an `@` with no version or digest after it")
	case strings.Contains(version, ":"):
		if !digestPattern.MatchString(version) {
			return fail("its digest must be `sha256:` & 64 hex chars, or `sha512:` & 128 hex chars")
		}
		image.Digest = version
	case image.Tag != "":
		return fail(fmt.Sprintf("it has both a tag (%q) & a version (%q), use only one of them", image.Tag, version))
	case IsExactVersion(version) || (versionTagPattern.MatchString(version) && tagPattern.MatchString(version)):
		image.Tag = version
	default:
		if parsed, err := ParseRange(version); err == nil {
			image.Range = parsed
		} else if tagPattern.MatchString(version) {
			image.Tag = version
		} else {
			return fail(fmt.Sprintf("%q is not a valid version range, tag or digest", version))
		}
	}

	if image.Tag == "" && image.Digest == "" && image.Range == nil {
		image.Tag, image.DefaultTag = "latest", true
	}
	return PluginRef{Use: use, Image: &image}, nil
}

// ParseProxyRef parses the image of the proxy, the bot config's `proxy.image`: an image reference as a plugin's `use`
// is, except that a short name & a script are not allowed. Empty is the official proxy image, `latest`.
func ParseProxyRef(image string) (PluginRef, error) {
	if image == "" {
		image = OfficialProxyRepository
	}
	if name, _, _ := strings.Cut(image, "@"); !strings.Contains(name, "/") || strings.HasPrefix(image, ".") {
		return PluginRef{}, &InvalidPluginRefError{
			Use: image, Reason: "it must be an image with a repository, eg: ghcr.io/acme/proxy",
		}
	}
	return ParsePluginRef(image, RolePlatform)
}

// invalidRepository says why name is not a valid repository (with an optional registry), empty when it is.
func invalidRepository(name string) string {
	parts := strings.Split(name, "/")
	if isRegistry(parts[0]) {
		if !registryPattern.MatchString(parts[0]) {
			return "its registry is not a valid host"
		}
		parts = parts[1:]
	}
	if len(parts) == 0 {
		return "it has a registry but no repository"
	}
	for _, part := range parts {
		if !repoPartPattern.MatchString(part) {
			return "it is not a valid image name, or the short name of an official plugin"
		}
	}
	return ""
}
