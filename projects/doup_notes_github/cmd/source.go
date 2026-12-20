package main

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// source is where the notes are, as ecosystem plugins give it, see README.md.
type source struct {
	owner, name string
	// directory is where the package lives in the repository, without a leading or trailing `/`, or empty for its root.
	directory string
	// prefixes are the tag prefixes of the package's tags, in order of preference, without repeats.
	prefixes []string
	// ref is where changelogs are read, or empty for the default branch.
	ref string
}

var (
	repoPart  = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	shorthand = regexp.MustCompile(`^(?:github:)?([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)$`)
	scp       = regexp.MustCompile(`^git@([^:/\s]+):(.+)$`)
)

func invalid(member, why string) error {
	return sdk.NewError(sdk.ErrInvalidInput, "the source is unusable: "+member+" "+why, errors.New(member+" "+why))
}

// parseSource reads the source an ecosystem plugin gave. serverURL is the configured GitHub web address, the only host
// a
// repository URL may be on.
func parseSource(raw map[string]any, serverURL string) (source, error) {
	var src source

	repository, ok := raw["repository"].(string)
	if !ok || strings.TrimSpace(repository) == "" {
		return src, invalid("repository", "must be a string, a GitHub URL or owner/name")
	}
	owner, name, err := parseRepository(repository, serverURL)
	if err != nil {
		return src, err
	}
	src.owner, src.name = owner, name

	if v, ok := raw["directory"]; ok && v != nil {
		dir, ok := v.(string)
		if !ok {
			return src, invalid("directory", "must be a string")
		}
		if src.directory, err = parseDirectory(dir); err != nil {
			return src, err
		}
	}

	src.prefixes = []string{""}
	if v, ok := raw["tagPrefixes"]; ok && v != nil {
		list, ok := v.([]any)
		if !ok || len(list) == 0 {
			return src, invalid("tagPrefixes", "must be a list of at least one string")
		}
		src.prefixes = src.prefixes[:0]
		for _, item := range list {
			prefix, ok := item.(string)
			if !ok {
				return src, invalid("tagPrefixes", "must hold only strings")
			}
			if !contains(src.prefixes, prefix) {
				src.prefixes = append(src.prefixes, prefix)
			}
		}
	}

	if v, ok := raw["ref"]; ok && v != nil {
		ref, ok := v.(string)
		if !ok || ref == "" || hasUnsafe(ref) || hasDotDot(ref) {
			return src, invalid("ref", "must be a branch, tag or commit without whitespace, control characters or ..")
		}
		src.ref = ref
	}
	return src, nil
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

func hasUnsafe(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0
}

func hasDotDot(s string) bool {
	for _, segment := range strings.Split(s, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
}

// parseDirectory is dir as a clean path within the repository, which is empty for its root.
func parseDirectory(dir string) (string, error) {
	if strings.HasPrefix(dir, "/") || strings.IndexFunc(dir, unicode.IsControl) >= 0 || hasDotDot(dir) {
		return "", invalid("directory", "must be a path within the repository")
	}
	var kept []string
	for _, segment := range strings.Split(dir, "/") {
		if segment != "" && segment != "." {
			kept = append(kept, segment)
		}
	}
	return strings.Join(kept, "/"), nil
}

// parseRepository reads a GitHub URL as registries publish them, or owner/name, on serverURL's host.
func parseRepository(raw, serverURL string) (owner, name string, err error) {
	raw = strings.TrimSpace(raw)
	if i := strings.IndexAny(raw, "#?"); i >= 0 {
		raw = raw[:i]
	}
	if m := shorthand.FindStringSubmatch(raw); m != nil {
		return checkParts(m[1], m[2])
	}
	host, path, web := "", "", false
	if m := scp.FindStringSubmatch(raw); m != nil {
		host, path = m[1], m[2]
	} else {
		u, err := url.Parse(strings.TrimPrefix(raw, "git+"))
		if err != nil || u.Host == "" {
			return "", "", invalid("repository", "must be a GitHub URL or owner/name")
		}
		switch u.Scheme {
		case "https", "http":
			host, web = u.Host, true
		case "git", "ssh":
			host = u.Hostname()
		default:
			return "", "", invalid("repository", "must be a GitHub URL or owner/name")
		}
		path = u.Path
	}
	server, err := url.Parse(serverURL)
	if err != nil {
		return "", "", invalid("repository", "can't be checked against the configured GitHub")
	}
	want := server.Hostname()
	if web {
		want = server.Host
	}
	if strings.TrimPrefix(strings.ToLower(host), "www.") != strings.TrimPrefix(strings.ToLower(want), "www.") {
		return "", "", invalid("repository", "must be on "+server.Host)
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 {
		return "", "", invalid("repository", "must name an owner & a repository")
	}
	return checkParts(parts[0], parts[1])
}

func checkParts(owner, name string) (string, string, error) {
	name = strings.TrimSuffix(name, ".git")
	for _, part := range []string{owner, name} {
		if !repoPart.MatchString(part) || strings.Trim(part, ".") == "" {
			return "", "", invalid("repository", "has an owner or a name with unusable characters")
		}
	}
	return owner, name, nil
}

// parseVersions normalizes versions, dropping the ones that repeat an earlier spelling. It returns the normalized
// versions & the spelling each was first given as.
func parseVersions(versions []string) ([]string, map[string]string, error) {
	var order []string
	given := map[string]string{}
	for _, v := range versions {
		n, ok := normalize(v)
		if !ok {
			return nil, nil, sdk.NewError(sdk.ErrInvalidInput, "the version "+quote(v)+" is not a semantic version",
				errors.New("version "+quote(v)+" is not a semantic version"))
		}
		if _, seen := given[n]; !seen {
			given[n] = v
			order = append(order, n)
		}
	}
	return order, given, nil
}

func quote(s string) string {
	if len(s) > 64 {
		s = s[:64] + "..."
	}
	return `"` + strings.ReplaceAll(s, `"`, `'`) + `"`
}
