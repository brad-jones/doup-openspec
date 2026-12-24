# Releasing doup

Every artifact of doup is released under one version, set at build time & published by merging a release pull request
that also commits the GitHub Action
([ADR-0035](decisions/0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)).
This is for maintainers. It's all done by [`.github/workflows/ci-cd.yaml`](../.github/workflows/ci-cd.yaml) & the
`release:*` tasks, which call the scripts in [`scripts/`](../scripts/).

## How it works

```
push to master --> context --> checks --> build --> test (6 platforms) --> release-prepare --> release PR
merge the release PR --> context --> release --> images, tag & GitHub release
```

1. **Every push to master** works out the next version from the conventional commits since the last release (`convco
   version --bump`, configured by [`.convco`](../.convco)). A breaking change bumps the major, or the minor while the
   major is `0`. A `feat` bumps the minor, & every other type the patch. The release PR's own `release:` commit bumps
   nothing, & is left out of the changelog.
2. **One Linux runner builds everything** with that version. It builds the proxy binaries first & pushes the proxy image
   as `ghcr.io/brad-jones/doup-openspec/proxy:next`, then builds `doup` holding that image's digest, so it runs exactly
   that proxy image by default
   ([ADR-0046](decisions/0046-push-the-proxy-image-as-next-before-building-doup-so-doup-pins-its-digest.md)). `next`
   moves with every push, so only its digest is relied on, & it is uploaded as the `proxy-digest` artifact. The runner
   then packages the `doup` & `doup_bindgen` archives. It also bundles the
   [GitHub Action](../projects/doup_action/README.md), with the version baked in & as the bundle's first line (`// doup
   action <version>`), & uploads it as the `action` artifact.
3. **The test matrix** smoke tests the archives of every platform on its own runner, & runs the integration tests where
   pixi can. Only the Linux legs run the Docker tests
   ([ADR-0032](decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)).
4. **`release-prepare`** drafts the release notes (see [Release notes](#release-notes)), then opens or updates the one
   release PR, `release: v<version>`, on the `release/next` branch. Its only changes are the release's entry in
   `CHANGELOG.md` & the action: `action.yml`, copied to the root from `projects/doup_action/`, & the bundle downloaded
   from the run, at `projects/doup_action/dist/index.js`. Both paths are git ignored, so `release-prepare.ts` force-adds
   them. Its description has the release notes, the notes' coverage report, a table of every artifact the merge will
   publish, & a hidden marker naming the workflow run that built them. A run that finishes after master has moved on,
   checked before & again after drafting, leaves the PR alone.

## Release notes

The release PR's notes are a draft written for doup's users, not a list of commits
([ADR-0066](decisions/0066-draft-release-notes-with-communique-on-opencode-in-the-release-pr.md)), & the release's
`CHANGELOG.md` entry is the same text
([ADR-0067](decisions/0067-use-the-release-notes-as-the-releases-changelog-entry.md)). `scripts/release-notes.ts` runs
[communique](https://github.com/jdx/communique) (installed by pixi) on the commits since the last release. The model
reads the commits, their pull requests & the OpenSpec changes they archive, & groups what users get under Keep a
Changelog's categories, leaving out CI, tests, refactors & dependency updates that change nothing for users.

- **The model & prompt** are in [`communique.toml`](../communique.toml): the project context, the style guide, &
  `[defaults]`, which send every request to OpenCode's OpenAI compatible endpoint with the `OPENCODE_API_KEY` secret. To
  change the model, change `model` there. If OpenCode refuses the requests communique sends, `openai_api = "responses"`
  or `openai_reasoning = "never"` there are the settings to try.
- **The coverage report**, collapsed below the notes, lists every commit since the last release as included, omitted or
  uncertain, with the reason, so you can see what was left out. A very long one is cut, & the `release-prepare` job's
  summary has it whole. It sits between `<!-- doup-release-review:start -->` & `<!-- doup-release-review:end -->`, & is
  stripped from the published notes like the artifacts section.
- **When no draft can be written**, eg: OpenCode is down, the key is missing, communique times out after 20 minutes, or
  the draft breaks a rule (a section named after a commit type, a hidden `doup-release` comment), the PR is still opened
  or updated, with convco's commit list as its notes & entry, as before drafting. A warning in place of the coverage
  report, & in the job's log, says why. Rewrite the notes for users before merging, or run the workflow again.
- **The `CHANGELOG.md` entry** is the notes under the version's heading, their headings one level down, inserted above
  the earlier releases' entries, which stay as they are. Editing the description updates it:
  [`release-changelog.yaml`](../.github/workflows/release-changelog.yaml) runs `task release:sync-changelog`, which
  commits the edited notes to `release/next`, keeping the entry's heading. Edit the description, not the file, as the
  next edit of the description overwrites the entry. Wait for that commit before merging, as a merge that beats it keeps
  the older entry. Like any push, it turns auto-merge off, so enable it afterwards.
- **Every refresh drafts again.** Each passing push to master with something to release regenerates the notes & replaces
  the PR's description, hand edits included, so edit just before merging.

To draft the notes of the unreleased commits locally, without changing anything, run:

```sh
OPENCODE_API_KEY=... task release:notes
```

It prints the notes, the `CHANGELOG.md` entry & the coverage report the release PR would get, & fails where the PR would
fall back to the commit list. It needs `GITHUB_TOKEN` or a `gh` login too. `MODEL=<model>` tries another model, &
`VERSION=<version>` another version. communique checks every link in the draft, so draft from commits that are pushed.

## Cutting a release

1. Open the `release: v<version>` pull request & check its artifacts table.
2. Check the notes in its description against the coverage report. Edit them if you like: the edited notes become the
   GitHub release's notes & the `CHANGELOG.md` entry. Leave the coverage section, the artifacts section & the marker
   comment below them as they are, with their hidden `<!-- doup-release... -->` comments.
3. Merge it, after the `Release Changelog` run of your last edit has finished.

The merge's run skips straight to the `release` job. It downloads the artifacts of the run named by the marker, & checks
the PR proposes this version, which isn't tagged yet, & that `doup --version` & the image binaries agree, & that `doup`
holds the digest in the `proxy-digest` artifact, in every platform's archive. It also checks the merge commit holds the
action: the root `action.yml`, a copy of its source, & the bundle, built with this version. Only then does it publish,
in this order:

1. The images, for `linux/amd64` & `linux/arm64`: `proxy`, `platform-github`, `notes-github`, `ecosystem-go`,
   `ecosystem-doup`, `ecosystem-cargo` & `ecosystem-javascript` under `ghcr.io/brad-jones/doup-openspec/`, each tagged
   `<version>` & `latest`. Every image but `proxy` is a plugin of [`projects/doup_plugins/`](../projects/doup_plugins/),
   found by its `plugin.yaml`, so a new plugin is published without touching the workflow or the release script. All but
   `proxy` are built & pushed now, each after the plugins it depends on: the ecosystems declare `notes-github` as their
   notes plugin by the digest it was just pushed as
   ([ADR-0048](decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)), so they come after it.
   `proxy` isn't rebuilt: the two tags are added to the image already pushed as `next`, the one `doup` holds the digest
   of.
2. Build provenance attestations for every image but `proxy`, signed by the release script itself as each image is
   pushed (so a new plugin image is attested without touching the workflow). The archives & the proxy image were already
   attested by the run that built them.
3. The tag `v<version>`, on the merge commit, & a GitHub release with the 12 archives, `checksums.txt` & the install
   scripts `install.sh` & `install.ps1` (from [`scripts/install/`](../scripts/install/), see
   [ADR-0045](decisions/0045-install-with-release-asset-scripts-verified-by-checksum-and-provenance.md)). As the merge
   commit holds the action, the tag is a usable action: `uses: brad-jones/doup-openspec@v<version>` runs doup
   `<version>`.

Nothing is rebuilt, so what's published is byte for byte what was tested.

## Going to 1.0.0

While the major is `0`, a breaking change only bumps the minor, so doup never reaches `1.0.0` by accident. When it's
ready, make one breaking commit that adds `treatMajorZeroAsStable: true` to [`.convco`](../.convco), eg: `feat!: declare
doup's interfaces stable`. That push's release PR proposes `v1.0.0`, & merging it releases it as usual. Don't tag
`v1.0.0` by hand: only the `release` job publishes the archives & images.

## Manual steps

- **A new image must be public.** The `org.opencontainers.image.source` label links each package to this public repo, &
  `proxy`, `platform-github` & `ecosystem-go` were public from their first push. If a new image starts private, as
  `notes-github`, `ecosystem-doup` & `ecosystem-cargo` may with the first release that has them, set it to public, once,
  in [the repo's packages](https://github.com/brad-jones?tab=packages&repo_name=doup-openspec), so doup can pull it
  without credentials.
- **A release PR whose artifacts expired.** Build artifacts are kept for 30 days. Merging an older release PR fails in
  the `release` job's download step, before anything is published. Run the workflow on master again (Actions → CI/CD →
  Run workflow) to refresh the PR with new artifacts, then merge that.
- **A release that failed after pushing the images.** Rerun the `release` job. Pushing the same image tags again is
  harmless, & the checks only refuse once the tag exists.
- **After a release, update this repo's own doup.** [`.github/workflows/update.yaml`](../.github/workflows/update.yaml)
  runs doup daily, with the action pinned to a release's commit, & the plugins pinned by [`doup.lock`](../doup.lock).
  Nothing bumps the action's pin until a GitHub Actions ecosystem plugin does, so run `task run:bump` & commit what it
  changes. It pins both of the action's `uses:` (the `update` & `rebase` jobs) to the latest release's commit, &
  re-locks the plugins with `doup lock --upgrade`, so the next run is the new doup with its plugins.
  [`doup.yaml`](../doup.yaml) lists `doup@^0.1` rather than leaving doup to add itself as `doup:<its own version>`, so
  any doup, a development build too, locks it to the newest release, apart from the version the action runs.

## Checking a release

```sh
gh release view v<version> --repo brad-jones/doup-openspec
gh attestation verify doup-linux-amd64.tar.gz --repo brad-jones/doup-openspec
gh attestation verify install.sh --repo brad-jones/doup-openspec
sha256sum --check --ignore-missing checksums.txt
gh attestation verify oci://ghcr.io/brad-jones/doup-openspec/proxy:<version> --repo brad-jones/doup-openspec
docker buildx imagetools inspect ghcr.io/brad-jones/doup-openspec/ecosystem-go:<version>
docker buildx imagetools inspect ghcr.io/brad-jones/doup-openspec/proxy:<version>  # the digest doup <version> runs
```

## Locally

The scripts run locally too, eg: `bun scripts/release-context.ts --repo brad-jones/doup-openspec HEAD` prints the
current & next versions, `task release:notes` drafts the release notes, & `VERSION=1.2.3 task build package` builds &
packages the archives into `dist/`. Local builds of the action go to the git ignored `projects/doup_action/bin/`, never
to its `dist/`, which only the release PR writes. Edit the action's `action.yml` in `projects/doup_action/`, never at
the root. Once a release PR is merged, master's root holds that release's `action.yml` & bundle until the next one. The
publishing steps (`release:images` & `release:github`) refuse to run outside CI.
