#!/bin/sh
# Installs doup from a GitHub release: curl -fsSL <url>/install.sh | sh
#
# DOUP_VERSION      the release to install, eg: 0.1.4 or v0.1.4. Default: the latest.
# DOUP_INSTALL_DIR  where to put doup. Default: $HOME/.local/bin.
# DOUP_DOWNLOAD_URL where releases are downloaded from, only changed by tests.
#
# See openspec/specs/release/install & docs/decisions/0045-*.md.

set -eu

repo="brad-jones/doup-openspec"

say() {
  printf '%s\n' "$*"
}

fail() {
  printf 'install.sh: %s\n' "$*" >&2
  exit 1
}

have() {
  command -v "$1" >/dev/null 2>&1
}

# Downloads URL ($1) to the file $2, returning non zero when it fails.
download() {
  if have curl; then
    curl -fsSL -o "$2" "$1"
  else
    wget -q -O "$2" "$1"
  fi
}

sha256_of() {
  if have sha256sum; then
    sha256sum "$1" | cut -d ' ' -f 1
  else
    shasum -a 256 "$1" | cut -d ' ' -f 1
  fi
}

detect_platform() {
  case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) fail "unsupported operating system $(uname -s), doup supports linux, darwin & windows (use install.ps1)" ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) fail "unsupported CPU $(uname -m), doup supports amd64 & arm64" ;;
  esac
}

main() {
  if ! have curl && ! have wget; then
    fail "curl or wget is needed to download doup, install one & run this again"
  fi
  have tar || fail "tar is needed to unpack doup, install it & run this again"
  if ! have sha256sum && ! have shasum; then
    fail "sha256sum or shasum is needed to verify doup, install one & run this again"
  fi

  detect_platform

  base="${DOUP_DOWNLOAD_URL:-https://github.com/$repo/releases}"
  base="${base%/}"
  if [ -n "${DOUP_VERSION:-}" ]; then
    url="$base/download/v${DOUP_VERSION#v}"
  else
    url="$base/latest/download"
  fi

  install_dir="${DOUP_INSTALL_DIR:-${HOME:?HOME is not set}/.local/bin}"
  # Absolute, so the PATH advice still works from another directory.
  case "$install_dir" in
    /*) ;;
    *) install_dir="$PWD/$install_dir" ;;
  esac
  archive="doup-$os-$arch.tar.gz"

  tmp="$(mktemp -d)"
  staged="$install_dir/.doup.new.$$"
  trap 'rm -rf "$tmp" "$staged"' EXIT INT TERM

  say "Downloading doup for $os/$arch"
  download "$url/checksums.txt" "$tmp/checksums.txt" ||
    fail "release not found: ${DOUP_VERSION:-latest}"
  download "$url/$archive" "$tmp/$archive" || fail "downloading $url/$archive failed"

  # Verify the checksum, then the provenance when gh can.
  expected="$(awk -v name="$archive" '$2 == name { print $1 }' "$tmp/checksums.txt")"
  [ -n "$expected" ] || fail "checksums.txt has no entry for $archive"
  actual="$(sha256_of "$tmp/$archive")"
  [ "$expected" = "$actual" ] || fail "checksum mismatch for $archive: expected $expected, got $actual"
  say "Checksum verified"

  if have gh && gh auth status >/dev/null 2>&1; then
    gh attestation verify "$tmp/$archive" --repo "$repo" >/dev/null 2>&1 ||
      fail "the build provenance of $archive could not be verified"
    say "Build provenance verified"
  else
    say "Build provenance was not verified, only the checksum was (it needs the GitHub CLI, logged in)"
  fi

  # Unpack, then rename into place, so a failure never leaves a partial doup.
  tar -xzf "$tmp/$archive" -C "$tmp" doup || fail "unpacking $archive failed"
  mkdir -p "$install_dir" || fail "creating $install_dir failed"
  cp "$tmp/doup" "$staged" || fail "copying doup into $install_dir failed"
  chmod 755 "$staged" || fail "making doup executable failed"
  mv -f "$staged" "$install_dir/doup" || fail "installing doup into $install_dir failed"

  version="$("$install_dir/doup" --version 2>/dev/null || true)"

  case ":$PATH:" in
    *":$install_dir:"*) ;;
    *)
      say ""
      say "$install_dir is not on your PATH. Add it with:"
      say "  export PATH=\"$install_dir:\$PATH\""
      ;;
  esac

  say ""
  say "Installed ${version:-doup} to $install_dir/doup"
}

main "$@"
