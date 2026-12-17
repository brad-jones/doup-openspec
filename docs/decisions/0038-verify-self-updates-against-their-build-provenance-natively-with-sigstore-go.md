---
status: accepted
date: 2026-12-17
decision-makers: Brad Jones
tags:
  - architecture
  - release
  - security
---

# Verify self-updates against their build provenance natively, with sigstore-go

## Context and Problem Statement

`doup self-update` downloads doup's latest release archive & replaces the running doup with the executable inside it.
Every archive has a build provenance attestation, a Sigstore bundle signed for the GitHub Actions run that built it (see
the `release/artifacts` spec), & the GitHub Action already refuses an archive whose provenance `gh attestation verify`
can't verify ([ADR-0034](0034-ship-a-node24-github-action-that-runs-the-doup-release-it-was-built-with.md)). GitHub also
gives a `sha256` digest of each release asset.

The Rust version only checked GitHub's digest. That catches a corrupt download, but not an asset swapped on the release
by anyone who can edit it, since GitHub then gives the new asset's digest. The binary being replaced is the one that
holds every secret of a bot, & a developer's machine doesn't have `gh`.

How does `doup self-update` know an archive is genuine before it runs it?

## Decision Drivers

- What replaces doup must provably be what doup's own CI built, as the Action already requires.
- It must work on any developer machine, anonymously, with nothing else installed (no `gh`, no token).
- Builds must stay CGO free on every platform.
- doup keeps nothing between runs outside its cache dir
  ([ADR-0037](0037-keep-doups-own-caches-under-one-cache-dir-and-leave-images-to-the-container-runtime.md)).

## Considered Options

- Verify the attestation natively with [sigstore-go](https://github.com/sigstore/sigstore-go)
- Shell out to `gh attestation verify`, as the Action does
- Check only GitHub's `sha256` digest, as the Rust version did
- Sign releases with a key of doup's own & embed its public key

## Decision Outcome

We chose "Verify the attestation natively with sigstore-go", which is the library `gh attestation verify` itself is
built on:

- **Both checks.** The archive must match GitHub's digest when one is given, & must always have its provenance verified.
  There's no flag to skip it.
- **Fetching the attestation.** It's fetched from GitHub's attestations API by the archive's `sha256` digest (`GET
  /repos/brad-jones/doup-openspec/attestations/sha256:<hex>`), which is readable anonymously for a public repo. A
  `GITHUB_TOKEN` (else `GH_TOKEN`) is sent to GitHub's API only, to lift its rate limit.
- **Policy.** The bundle must verify against Sigstore's public-good trusted root, with a signed certificate timestamp, a
  transparency log entry & an observer timestamp. Its certificate must be issued for
  `https://token.actions.githubusercontent.com`, with a subject alternative name under
  `https://github.com/brad-jones/doup-openspec/`, its statement must be a SLSA provenance
  (`https://slsa.dev/provenance/v1`), & its subject must be the archive's digest. That's what `gh attestation verify
  --repo brad-jones/doup-openspec` checks. Any workflow & branch of the repo is accepted, rather than only
  `.github/workflows/ci-cd.yaml@refs/heads/master`, so that renaming either never stops an older doup from updating, &
  so it checks what the Action checks.
- **Trusted root.** It comes through Sigstore's TUF repository, starting from the root embedded in sigstore-go, with the
  local cache turned off, so nothing is kept between runs & `doup cache` doesn't change. Each release ships with
  sigstore-go's newest embedded root.

We rejected "Shell out to `gh attestation verify`", because most machines doup self-updates on don't have `gh`, & `gh`
refuses to run without a token.

We rejected "Check only GitHub's `sha256` digest", because it proves the download is intact, not that doup's CI built
it.

We rejected "Sign releases with a key of doup's own", because it means guarding & rotating a long lived private key in
CI, when the keyless attestation every release already has proves more (which commit & which run built it).

### Consequences

- Good, because self-update gives the same guarantee as the Action, with nothing to install & no token.
- Good, because a tampered archive, or one attested by any other repo, is never unpacked.
- Bad, because sigstore-go & its dependencies grow the `doup` binary, estimated at roughly 10 to 18 MB (a 35 MB binary
  today). Measured once built, it's less: `doup-linux-amd64` grew by about 7.0 MB (20%), from 34,985,543 bytes in
  `v0.1.2` to 41,946,295, of which about 6.8 MB is `doup_selfupdate`.
- Bad, because every self-update also reaches Sigstore's TUF CDN, so it can't run where only GitHub is reachable.
- Neutral, because sigstore-go is pure Go, so the build stays CGO free.

### Confirmation

A spike verified the real `doup-linux-amd64.tar.gz` of `v0.1.2` anonymously with sigstore-go, built with
`CGO_ENABLED=0`, & failed a tampered copy, as it has no attestation. `doup_selfupdate`'s network tests keep doing that
against the latest release, & its unit tests cover the policy's rejections offline, against a committed bundle.

## More Information

- The behavior is specified by the `self-update/releases` spec.
- Decided while planning the `add-doup-self-update-command` OpenSpec change.
