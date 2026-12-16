# Releasing doup

Every artifact of doup is released under one version, set at build time & published by merging a release pull request
([ADR-0033](decisions/0033-release-every-artifact-under-one-version-published-by-merging-a-release-pr.md)). This is for
maintainers. It's all done by [`.github/workflows/ci-cd.yaml`](../.github/workflows/ci-cd.yaml) & the `release:*` tasks,
which call the scripts in [`scripts/`](../scripts/).

## How it works

```
push to master --> context --> checks --> build --> test (6 platforms) --> release-prepare --> release PR
merge the release PR --> context --> release --> images, tag & GitHub release
```

1. **Every push to master** works out the next version from the conventional commits since the last release (`convco
   version --bump`, configured by [`.convco`](../.convco)). A breaking change bumps the major, or the minor while the
   major is `0`. A `feat` bumps the minor, & every other type the patch. The release PR's own `release:` commit bumps
   nothing, & is left out of the changelog.
2. **One Linux runner builds everything** with that version, & packages the `doup` & `doup_bindgen` archives.
3. **The test matrix** smoke tests the archives of every platform on its own runner, & runs the integration tests where
   pixi can. Only the Linux legs run the Docker tests
   ([ADR-0032](decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)).
4. **`release-prepare`** opens or updates the one release PR, `release: v<version>`, on the `release/next` branch. Its
   only change is `CHANGELOG.md`. Its description has the release notes, a table of every artifact the merge will
   publish, & a hidden marker naming the workflow run that built them. A run that finishes after master has moved on
   leaves the PR alone.

## Cutting a release

1. Open the `release: v<version>` pull request & check its artifacts table.
2. Edit the notes in its description if you like. The edited notes become the GitHub release's notes. Leave the
   artifacts section & the marker comment below them as they are.
3. Merge it.

The merge's run skips straight to the `release` job. It downloads the artifacts of the run named by the marker, & checks
the PR proposes this version, which isn't tagged yet, & that `doup --version` & the image binaries agree. Only then does
it publish, in this order:

1. The images, for `linux/amd64` & `linux/arm64`: `ghcr.io/brad-jones/doup-openspec/proxy:<version>`, &
   `platform-github` & `ecosystem-go` tagged `<version>` & `latest`.
2. Build provenance attestations for every image. The archives were already attested by the run that built them.
3. The tag `v<version>`, on the merge commit, & a GitHub release with the 12 archives.

Nothing is rebuilt, so what's published is byte for byte what was tested.

## Going to 1.0.0

While the major is `0`, a breaking change only bumps the minor, so doup never reaches `1.0.0` by accident. When it's
ready, make one breaking commit that adds `treatMajorZeroAsStable: true` to [`.convco`](../.convco), eg: `feat!: declare
doup's interfaces stable`. That push's release PR proposes `v1.0.0`, & merging it releases it as usual. Don't tag
`v1.0.0` by hand: only the `release` job publishes the archives & images.

## Manual steps

- **A new image must be public.** The `org.opencontainers.image.source` label links each package to this public repo, &
  `proxy`, `platform-github` & `ecosystem-go` were public from their first push. If a new image ever starts private, set
  it to public, once, in [the repo's packages](https://github.com/brad-jones?tab=packages&repo_name=doup-openspec), so
  doup can pull it without credentials.
- **A release PR whose artifacts expired.** Build artifacts are kept for 30 days. Merging an older release PR fails in
  the `release` job's download step, before anything is published. Run the workflow on master again (Actions → CI/CD →
  Run workflow) to refresh the PR with new artifacts, then merge that.
- **A release that failed after pushing the images.** Rerun the `release` job. Pushing the same image tags again is
  harmless, & the checks only refuse once the tag exists.

## Checking a release

```sh
gh release view v<version> --repo brad-jones/doup-openspec
gh attestation verify doup-linux-amd64.tar.gz --repo brad-jones/doup-openspec
gh attestation verify oci://ghcr.io/brad-jones/doup-openspec/proxy:<version> --repo brad-jones/doup-openspec
docker buildx imagetools inspect ghcr.io/brad-jones/doup-openspec/ecosystem-go:<version>
```

## Locally

The scripts run locally too, eg: `bun scripts/release-context.ts --repo brad-jones/doup-openspec HEAD` prints the
current & next versions, & `VERSION=1.2.3 task build package` builds & packages the archives into `dist/`. The
publishing steps (`release:images` & `release:github`) refuse to run outside CI.
