package src

import (
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Stream is one of a container's output streams.
type Stream int

const (
	Stdout Stream = iota + 1
	Stderr
)

func (s Stream) String() string {
	switch s {
	case Stdout:
		return "stdout"
	case Stderr:
		return "stderr"
	default:
		return fmt.Sprintf("Stream(%d)", int(s))
	}
}

// Mount binds a host path into a container.
type Mount struct {
	// Source is the absolute path on the host, it must exist.
	Source string
	// Target is the absolute path inside the container.
	Target string
	// ReadOnly stops the container writing to it.
	ReadOnly bool
}

// File is written into a container before its process starts, never to the host's filesystem.
type File struct {
	// Path is the absolute path inside the container. Missing parent directories are created.
	Path string
	// Content is what the file holds.
	Content []byte
	// Mode is its permission bits, 0644 when zero.
	Mode fs.FileMode
}

// defaultFileMode is a File's mode when it has none.
const defaultFileMode fs.FileMode = 0o644

// Spec describes a container. Anything left empty takes the image's default.
type Spec struct {
	// Image to run, eg: "docker.io/library/busybox:stable", with a tag, a digest (`@sha256:...`) or both. The tag
	// defaults to `latest`. Pulled when it's missing. It may also be a local image ID that Runtime.LocalImage gave
	// (`sha256:...`), which is never pulled.
	Image string

	// Entrypoint overrides the image's entrypoint when not empty.
	Entrypoint []string

	// Command is the argv given to the entrypoint, the image's default command when empty. There's no implicit shell.
	Command []string

	// Env holds extra environment variables as `KEY=value`. When a key is repeated the last one wins, so appending to
	// a caller's Env forces a value.
	Env []string

	// WorkingDir is the command's working directory, absolute, the image's default when empty.
	WorkingDir string

	// User to run as, `uid[:gid]` or a name known to the image, the image's default when empty. See OwnerOf.
	User string

	// Mounts are the host paths bound into the container.
	Mounts []Mount

	// Files are written into the container before it starts. They can't be used with ReadOnlyRoot.
	Files []File

	// Capabilities are the only Linux capabilities the container gets, eg: "CHOWN" (or "CAP_CHOWN"), as every
	// container drops all of them otherwise. NET_RAW, NET_ADMIN & ALL can never be granted.
	Capabilities []string

	// ReadOnlyRoot makes the container's root filesystem read-only.
	ReadOnlyRoot bool

	// Output, when set, is called with every line the container writes, as it's written. A started process only
	// sends it stderr, as its stdout is read through Process.Stdout. It's called from one goroutine per container.
	Output func(stream Stream, line string)
}

// forbiddenCapabilities can never be granted: with them a container could send raw packets or change its own
// addresses & routes, & so pass for a member of another sandbox's network (ADR-0006 safeguard 2).
var forbiddenCapabilities = map[string]bool{"NET_RAW": true, "NET_ADMIN": true, "ALL": true}

// capabilityName is what a capability is called, once upper-cased & without its `CAP_` prefix.
var capabilityName = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// normalized checks a spec & returns the copy a strategy is given: env de-duplicated, capabilities upper-cased
// without their `CAP_` prefix & file modes defaulted. A spec it rejects is an *InvalidSpecError naming the offender.
func (s *Spec) normalized() (Spec, error) {
	out := *s
	if strings.TrimSpace(s.Image) == "" {
		return out, &InvalidSpecError{Reason: "an image must be given"}
	}
	for _, env := range s.Env {
		if key, _, ok := strings.Cut(env, "="); !ok || key == "" {
			return out, &InvalidSpecError{Reason: fmt.Sprintf("env %q is not KEY=value", env)}
		}
	}
	for _, m := range s.Mounts {
		if !filepath.IsAbs(m.Source) {
			return out, &InvalidSpecError{Reason: fmt.Sprintf("mount source %q is not an absolute path", m.Source)}
		}
		if !path.IsAbs(m.Target) {
			return out, &InvalidSpecError{Reason: fmt.Sprintf("mount target %q is not an absolute path", m.Target)}
		}
	}
	if s.WorkingDir != "" && !path.IsAbs(s.WorkingDir) {
		return out, &InvalidSpecError{Reason: fmt.Sprintf("working dir %q is not an absolute path", s.WorkingDir)}
	}
	if len(s.Files) > 0 && s.ReadOnlyRoot {
		return out, &InvalidSpecError{Reason: "files can't be written into a container with a read-only root"}
	}
	out.Files = make([]File, len(s.Files))
	for i, f := range s.Files {
		if !path.IsAbs(f.Path) || path.Clean(f.Path) == "/" {
			return out, &InvalidSpecError{Reason: fmt.Sprintf("file path %q is not an absolute path to a file", f.Path)}
		}
		if f.Mode&^fs.ModePerm != 0 {
			return out, &InvalidSpecError{Reason: fmt.Sprintf("file %q has mode %s, only permission bits are allowed",
				f.Path, f.Mode)}
		}
		f.Path = path.Clean(f.Path)
		if f.Mode == 0 {
			f.Mode = defaultFileMode
		}
		out.Files[i] = f
	}
	out.Capabilities = make([]string, 0, len(s.Capabilities))
	for _, capability := range s.Capabilities {
		name := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(capability)), "CAP_")
		if forbiddenCapabilities[name] {
			return out, &InvalidSpecError{Reason: fmt.Sprintf("the capability %q can never be granted", capability)}
		}
		if !capabilityName.MatchString(name) {
			return out, &InvalidSpecError{Reason: fmt.Sprintf("%q is not a capability", capability)}
		}
		out.Capabilities = append(out.Capabilities, name)
	}
	out.Env = dedupeEnv(s.Env)
	return out, nil
}

// dedupeEnv keeps the last value of every key, at the position the key first appeared.
func dedupeEnv(env []string) []string {
	if len(env) == 0 {
		return nil
	}
	index := make(map[string]int, len(env))
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if i, ok := index[key]; ok {
			out[i] = entry
			continue
		}
		index[key] = len(out)
		out = append(out, entry)
	}
	return out
}

// commandOf is what a spec runs, for messages.
func commandOf(spec *Spec) []string {
	return append(append([]string(nil), spec.Entrypoint...), spec.Command...)
}
