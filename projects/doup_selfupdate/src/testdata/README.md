# Test fixtures

The unit tests in `provenance_test.go` verify a real attestation offline from these files. Both are formatted by
`dprint`, which changes only their whitespace: a bundle's signature covers its base64 payload, not its JSON.

## `doup-linux-amd64.tar.gz.sigstore.json`

The Sigstore bundle of the build provenance attestation of release `v0.1.2`'s `doup-linux-amd64.tar.gz`, whose `sha256`
is `a63a08dcbe5676304e1cd8e1c46da8013b7aa2aa893c3d7caa9d916099105c35`. It is the `bundle` of the first attestation of:

```bash
curl -sS https://api.github.com/repos/brad-jones/doup-openspec/attestations/sha256:a63a08dcbe5676304e1cd8e1c46da8013b7aa2aa893c3d7caa9d916099105c35 \
  | pixi run -- jaq '.attestations[0].bundle' > doup-linux-amd64.tar.gz.sigstore.json
```

Its statement is a SLSA provenance (`https://slsa.dev/provenance/v1`) of every archive of `v0.1.2`, that archive among
them, signed for `https://github.com/brad-jones/doup-openspec/.github/workflows/ci-cd.yaml@refs/heads/master`.

## `trusted_root.json`

Sigstore's public-good trusted root, as sigstore-go fetched it through TUF on 2026-12-17: the `trusted_root.json` target
of `https://tuf-repo-cdn.sigstore.dev`, starting from the root embedded in sigstore-go, with no local cache.

## Refreshing them

Neither needs refreshing while the bundle still verifies against the root: keys in a trusted root are checked against
the time the bundle was signed, not the time it's verified. To refresh the trusted root, run a throwaway program that
calls `tuf.New` with `tuf.DefaultOptions()` (with `DisableLocalCache: true`) & writes `GetTarget("trusted_root.json")`
to `trusted_root.json`. To refresh the bundle, fetch the attestation of another release's archive as above, & update the
digest the tests use.
