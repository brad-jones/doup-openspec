# doup_notes_github

doup's official GitHub notes plugin. It reads the release notes of some versions of a package from the GitHub (or GitHub
Enterprise Server) repository the package is developed in: its releases first, then its changelogs. It implements the
[notes interface](../../../doup_plugin/notes.openrpc.yaml)
([ADR-0047](../../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)): one
method, `fetchReleaseNotes(source, versions)`. Like every plugin, it is an OCI container speaking JSON-RPC over its
stdio ([ADR-0002](../../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md)), served by
[`doup_plugin`](../../../doup_plugin/)'s SDK, & it talks to GitHub through its REST API with
[go-github](https://github.com/google/go-github)
([ADR-0026](../../../../docs/decisions/0026-talk-to-github-through-its-rest-api-with-go-github.md)).

It is an executable only: nothing imports it, so there is no `lib.go` or `src/`. The code is in [`cmd/`](cmd/).

## Using it

An ecosystem plugin never calls it: it declares it as an image label pinned by digest
([ADR-0048](../../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)), returns
sources naming it from `resolveSources`, & the host calls it for the versions the ecosystem has no notes for.

```dockerfile
LABEL dev.doup.notes.github="github@sha256:<digest of notes-github>"
```

The official Go ecosystem plugin declares it. The short name `github` expands to the image
`ghcr.io/brad-jones/doup-openspec/notes-github`. The plugin runs with its ecosystem's `with`, secrets & network, so a
repo config that gives an ecosystem `github_token` & `github_api_url` gives them to this plugin too.

## The source

A source is an object, as `resolveSources` returns it
([ADR-0049](../../../../docs/decisions/0049-describe-a-github-notes-source-by-repository-directory-tag-prefixes-and-ref.md)):

| Member        | Required | What it is                                                                                                 |
| ------------- | -------- | ---------------------------------------------------------------------------------------------------------- |
| `repository`  | yes      | A GitHub URL in any form a registry publishes, or `owner/name` (see below).                                |
| `directory`   | no       | Where the package lives in the repository, eg: `crates/foo`. Its `CHANGELOG.md` is read before the root's. |
| `tagPrefixes` | no       | How the package's tags are named, in order of preference. At least one string. `[""]` when left out.       |
| `ref`         | no       | The branch, tag or commit changelogs are read at. The default branch when left out.                        |

- **`repository`** is `https://github.com/acme/foo`, `git+ssh://git@github.com/acme/foo.git`,
  `git@github.com:acme/foo.git`, `github:acme/foo` or `acme/foo`, with or without `www.`. What follows the repository
  (`/tree/main/x`, a query, a fragment) & a `.git` suffix are ignored. It must be on the configured GitHub, so a GitLab
  URL is `InvalidInput`.
- **`tagPrefixes`**: a tag belongs to a version when it is `<prefix><separator>[v]<version>`, `separator` being `@`,
  `-`, `_` or `/`, or just `[v]<version>` for the empty prefix. Prefixes match ignoring case, with `-` & `_` equal, &
  may hold `/`. Build metadata (`+incompatible`) is ignored. A tag that matches none of the listed prefixes is never
  taken for the package, so leave `""` out when a bare `v1.2.3` is another package's. Of several releases for a version
  the one with the earliest prefix wins.
- Versions are `major.minor.patch[-prerelease]`, with an optional `v`, & come back exactly as given. Anything else is
  `InvalidInput`.

What each ecosystem passes:

| Ecosystem | `repository` from                         | `directory`            | `tagPrefixes`                                 |
| --------- | ----------------------------------------- | ---------------------- | --------------------------------------------- |
| Cargo     | the crate's `repository` on crates.io     | the crate's, if known  | `["my-crate", ""]`                            |
| Bun & npm | `package.json`'s `repository` (any form)  | `repository.directory` | `["@scope/pkg", "pkg", ""]`                   |
| Go        | the module's origin or GitHub module path | the module's sub dir   | `["service/s3"]`, or `[""]` for a root module |

A Go pseudo-version has no release, so its source holds its commit as `ref`.

## What it returns

For each requested version, in the order given & without repeats:

1. **The GitHub release** whose tag belongs to the version, with its page as the URL & its description as the body.
   Drafts & releases without a description are ignored. Releases are read newest first, until every version has one, up
   to 10 pages of 100.
2. **Otherwise the version's section of a changelog**: `<directory>/CHANGELOG.md`, then `CHANGELOG.md`, read at `ref`. A
   section starts at an ATX heading (`## [1.2.3] - 2024-01-31`, `## v1.2.3`, `## pkg@1.2.3`, `## 1.2.3`) whose first
   word that is a version is the version, & runs to the next heading of the same or a higher level, so changesets' `###
   Patch Changes` are in it. Headings in fenced code & setext headings (`1.2.3` over `=====`) don't count. The URL links
   to the heading's anchor. Changelogs are read whatever their size, up to 16 MiB.

A version with neither is left out, not failed. A body over 16 KiB is cut at a line break & ends with a link to the full
notes.

## Settings

A plugin is configured by env vars, one per entry of its `with`, its key upper-cased
([ADR-0025](../../../../docs/decisions/0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)). Unknown
settings are ignored.

| Setting             | Env var             | Required | What it is                                                                                                |
| ------------------- | ------------------- | -------- | --------------------------------------------------------------------------------------------------------- |
| `github_token`      | `GITHUB_TOKEN`      | no       | The token to authenticate with: printable ASCII without whitespace. Public repositories work without one. |
| `github_api_url`    | `GITHUB_API_URL`    | no       | The base URL of GitHub's API, `http` or `https`. `https://api.github.com` if unset.                       |
| `github_server_url` | `GITHUB_SERVER_URL` | no       | GitHub's web address, to recognise repository URLs & link to changelogs.                                  |

- Without `github_server_url` it is the API's origin without a leading `api.` on its host, else the API's origin when
  its path ends with `/api/v3`, else `https://github.com`. For GitHub Enterprise Server `github_api_url:
  https://ghe.example.com/api/v3` is enough.
- With the proxy on, `GITHUB_TOKEN` holds the proxy's placeholder, which the proxy swaps for the token on the way to the
  secret's hosts. The token is only sent to the API, never put in an error or a log, & a redirect is only followed
  within the API's own origin, so a renamed repository works & the token never leaves.
- **Invalid config**: the plugin keeps serving & fails every call with `InvalidConfig`, whose causes name each invalid
  setting by its env var, never its value, before it sends anything.

## Errors

| Kind              | When                                                                                       |
| ----------------- | ------------------------------------------------------------------------------------------ |
| `InvalidInput`    | The source or a version is unusable. The message says which member or version.             |
| `InvalidConfig`   | A setting is invalid.                                                                      |
| `Http`            | A request failed: a rate limit, a refused token, an unreachable GitHub or a redirect away. |
| `InvalidResponse` | GitHub answered with something that isn't what its API documents.                          |

A repository that doesn't exist, or that the token can't see (GitHub answers `404` for both), has no notes & isn't an
error, nor is a repository without releases or a changelog.

## Building & testing

- `task plugins:compile:plugin PLUGIN=notes/github` cross compiles `linux/amd64` & `linux/arm64` into `bin/` & `task
  plugins:build:image PLUGIN=notes/github` packages the host's architecture into a local `FROM scratch` image, which is
  only ever run as a Linux container, so it isn't built for other platforms. `task build` builds it.
- Unit tests are beside the code in `cmd/`, against a fake GitHub in process. `tests/e2e/` builds the binary & drives it
  over the notes interface, as the host does (`task test:e2e`).
- It has no generated code: its interface's bindings are `doup_plugin`'s, regenerated by `task plugin:generate`.
