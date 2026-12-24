package src

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
)

// HostRevision is the revision of core's own part in building a pull request. Bump it whenever a change to core should
// rebuild every open pull request, eg: a change to the pull request body or commit message, or to how updates are
// applied. It isn't doup's version, so a release that changes nothing here rebuilds nothing.
const HostRevision = 2

// hashLen is how many hex chars each part of a fingerprint is cut to.
const hashLen = 8

// The parts of a rendered fingerprint, in order.
const (
	partHost          = "host"
	partPlatform      = "platform"
	partPlatformWith  = "platform-with"
	partEcosystem     = "ecosystem"
	partEcosystemWith = "ecosystem-with"
	// partPair is only rendered when the update has another pull request linked from its body.
	partPair = "pair"
)

// Fingerprint records what built a pull request, so it can be rebuilt when that changes. It renders as
// `host=<rev>,platform=<hash>,platform-with=<hash>,ecosystem=<hash>,ecosystem-with=<hash>`, then `,pair=<number>` when
// the pull request's body links to the dependency's other pull request. The pair isn't part of what ChangesSince
// compares, as it is only known once every pull request of a dependency exists: see PairOf.
type Fingerprint struct {
	Host          int
	Platform      string
	PlatformWith  string
	Ecosystem     string
	EcosystemWith string
	// Pair is the number of the dependency's other pull request linked from the body, 0 for none.
	Pair int64
}

// NewFingerprint is the fingerprint of the current host revision, with a platform & an ecosystem plugin running the
// images pinned to the given digests, with their `with` as written in the config file.
func NewFingerprint(platformDigest string, platformWith map[string]any, ecosystemDigest string,
	ecosystemWith map[string]any,
) Fingerprint {
	return Fingerprint{
		Host:          HostRevision,
		Platform:      shortDigest(platformDigest),
		PlatformWith:  hashWith(platformWith),
		Ecosystem:     shortDigest(ecosystemDigest),
		EcosystemWith: hashWith(ecosystemWith),
	}
}

func (f Fingerprint) String() string {
	out := fmt.Sprintf("%s=%d,%s=%s,%s=%s,%s=%s,%s=%s", partHost, f.Host, partPlatform, f.Platform,
		partPlatformWith, f.PlatformWith, partEcosystem, f.Ecosystem, partEcosystemWith, f.EcosystemWith)
	if f.Pair > 0 {
		out += fmt.Sprintf(",%s=%d", partPair, f.Pair)
	}
	return out
}

// WithPair is the fingerprint with the number of the other pull request its body links to.
func (f Fingerprint) WithPair(number int64) Fingerprint {
	f.Pair = number
	return f
}

// PairOf is the number of the other pull request a rendered fingerprint says the body links to, 0 for none.
func PairOf(recorded string) int64 {
	for pair := range strings.SplitSeq(recorded, ",") {
		if key, value, ok := strings.Cut(strings.TrimSpace(pair), "="); ok && key == partPair {
			number, _ := strconv.ParseInt(value, 10, 64)
			return max(number, 0)
		}
	}
	return 0
}

// DoupChange is something that changed in what builds a pull request.
type DoupChange int

const (
	// ChangeUnrecorded is a pull request with no fingerprint doup knows, eg: an empty one.
	ChangeUnrecorded DoupChange = iota
	ChangeHost
	ChangePlatform
	ChangePlatformWith
	ChangeEcosystem
	ChangeEcosystemWith
)

func (c DoupChange) String() string { return c.describe(false) }

// describe is the change as words, for a grouped pull request's several ecosystem plugins when group is set.
func (c DoupChange) describe(group bool) string {
	switch {
	case group && c == ChangeEcosystem:
		return "an ecosystem plugin changed"
	case group && c == ChangeEcosystemWith:
		return "an ecosystem plugin's config changed"
	}
	switch c {
	case ChangeHost:
		return "doup itself changed"
	case ChangePlatform:
		return "the platform plugin changed"
	case ChangePlatformWith:
		return "the platform plugin's config changed"
	case ChangeEcosystem:
		return "the ecosystem plugin changed"
	case ChangeEcosystemWith:
		return "the ecosystem plugin's config changed"
	default:
		return "it recorded no fingerprint"
	}
}

// ChangesSince lists what changed since a pull request recorded the rendered fingerprint recorded, empty when nothing
// did. It is lenient, so a fingerprint from another doup can still be compared: unknown parts are ignored & a missing
// part counts as changed. A fingerprint with none of the known parts is ChangeUnrecorded alone.
func (f Fingerprint) ChangesSince(recorded string) []DoupChange {
	parts := map[string]string{}
	for pair := range strings.SplitSeq(recorded, ",") {
		if key, value, ok := strings.Cut(strings.TrimSpace(pair), "="); ok {
			parts[key] = value
		}
	}
	current := []struct {
		key    string
		value  string
		change DoupChange
	}{
		{partHost, strconv.Itoa(f.Host), ChangeHost},
		{partPlatform, f.Platform, ChangePlatform},
		{partPlatformWith, f.PlatformWith, ChangePlatformWith},
		{partEcosystem, f.Ecosystem, ChangeEcosystem},
		{partEcosystemWith, f.EcosystemWith, ChangeEcosystemWith},
	}
	known := 0
	var changes []DoupChange
	for _, part := range current {
		value, ok := parts[part.key]
		if ok {
			known++
		}
		if !ok || value != part.value {
			changes = append(changes, part.change)
		}
	}
	if known == 0 {
		return []DoupChange{ChangeUnrecorded}
	}
	return changes
}

// literalWith is the `with` of the plugin named name as written in the config file, the file's shared `with` merged
// in (the plugin's own keys winning), with `${env:...}` & `${secret:...}` references unresolved & env overrides
// ignored. It is empty when there is no file (literal is nil), eg: a config built from env vars alone.
func literalWith(literal *doupconfig.DoupRepoConfigFile, name string) map[string]any {
	with := map[string]any{}
	if literal == nil {
		return with
	}
	for _, plugin := range literal.Plugins() {
		if plugin.Name() == name {
			maps.Copy(with, literal.With)
			maps.Copy(with, plugin.With)
			break
		}
	}
	return with
}

// shortDigest is the start of a `<algorithm>:<hex>` digest's hex, or of a hash of digest when it's anything else.
func shortDigest(digest string) string {
	if _, hexPart, ok := strings.Cut(digest, ":"); ok && len(hexPart) >= hashLen && isHex(hexPart) {
		return hexPart[:hashLen]
	}
	return shortHash([]byte(digest))
}

// hashWith is a short hash of with as canonical JSON (object keys sorted), so only a change to its keys or values
// changes it, never their order. No with is the same as an empty one.
func hashWith(with map[string]any) string {
	if with == nil {
		with = map[string]any{}
	}
	// encoding/json sorts map keys, & a with only ever holds scalars.
	data, err := json.Marshal(with)
	if err != nil {
		data = []byte(fmt.Sprint(with))
	}
	return shortHash(data)
}

func shortHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:hashLen]
}

func isHex(s string) bool {
	_, err := hex.DecodeString(s[:len(s)&^1])
	return err == nil
}

// groupFingerprint is the fingerprint of a grouped pull request whose updates are of the ecosystem plugins named by
// plugins: the host & platform parts of the repo's fingerprints (every plugin's are the same), & as its ecosystem &
// ecosystem-with parts a short hash of each plugin's name & part, plugins sorted by name. So a change to any of the
// plugins' images or `with` changes it, & the rendered shape is a single plugin's.
func groupFingerprint(fingerprints map[string]Fingerprint, plugins []string) Fingerprint {
	plugins = slices.Sorted(slices.Values(plugins))
	plugins = slices.Compact(plugins)
	var group Fingerprint
	var ecosystem, with strings.Builder
	for i, plugin := range plugins {
		f := fingerprints[plugin]
		if i == 0 {
			group = Fingerprint{Host: f.Host, Platform: f.Platform, PlatformWith: f.PlatformWith}
		}
		fmt.Fprintf(&ecosystem, "%s=%s\x00", plugin, f.Ecosystem)
		fmt.Fprintf(&with, "%s=%s\x00", plugin, f.EcosystemWith)
	}
	group.Ecosystem = shortHash([]byte(ecosystem.String()))
	group.EcosystemWith = shortHash([]byte(with.String()))
	return group
}

// fingerprintOf is the current fingerprint of u's pull request: its plugin's, or a grouped update's combined one.
func fingerprintOf(fingerprints map[string]Fingerprint, u *PlannedUpdate) Fingerprint {
	if u.IsGroup() {
		return groupFingerprint(fingerprints, u.Plugins())
	}
	return fingerprints[u.Plugin]
}
