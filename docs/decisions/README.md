# Architecture Decision Records

This directory records **why doup is built the way it is**, as [MADR](https://adr.github.io/madr/) Architecture Decision
Records. It complements [OpenSpec](../../openspec/), see
[ADR-0000](0000-record-decisions-with-madr-alongside-openspec.md):

- `openspec/specs/` says **what** doup does (observable behavior).
- `docs/decisions/` says **why** doup is built the way it is (decisions that outlive a single change).
- `openspec/changes/<name>/design.md` says **how** one change is built, linking to any ADRs it creates or relies on.

Create, accept, reject or supersede ADRs with the `adr` skill. New ADRs start from [adr-template.md](adr-template.md).

## Decisions

| ADR                                                                                                                | Title                                                                                                                               | Status                 |
| ------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------- | ---------------------- |
| [0000](0000-record-decisions-with-madr-alongside-openspec.md)                                                      | Record architecture decisions with MADR alongside OpenSpec                                                                          | accepted               |
| [0001](0001-build-the-host-in-go.md)                                                                               | Build the doup host in Go                                                                                                           | accepted               |
| [0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)                                                       | Plugins are OCI containers speaking JSON-RPC 2.0 over stdio                                                                         | accepted               |
| [0003](0003-build-the-cli-with-cobra-and-fang.md)                                                                  | Build the CLI with cobra & fang                                                                                                     | accepted               |
| [0004](0004-container-runtime-behind-a-strategy.md)                                                                | Run containers through a pluggable runtime strategy                                                                                 | accepted               |
| [0005](0005-plugins-access-secrets-only-through-a-proxy.md)                                                        | Plugins access secrets only through a proxy                                                                                         | accepted               |
| [0006](0006-share-one-proxy-across-plugins.md)                                                                     | Share one proxy across all plugins                                                                                                  | accepted               |
| [0007](0007-describe-the-plugin-interface-with-extended-openrpc.md)                                                | Describe the plugin interface with an extended OpenRPC                                                                              | accepted               |
| [0008](0008-generate-plugin-bindings-with-our-own-generator.md)                                                    | Generate plugin bindings with our own generator                                                                                     | accepted               |
| [0009](0009-use-content-length-framing.md)                                                                         | Use Content-Length framing for JSON-RPC messages                                                                                    | accepted               |
| [0010](0010-script-plugins-declare-dependencies-inline.md)                                                         | Script plugins declare their dependencies inline                                                                                    | accepted               |
| [0011](0011-log-with-slog-and-trace-with-opentelemetry.md)                                                         | Log with slog & trace with OpenTelemetry, exported only when configured                                                             | superseded by ADR-0031 |
| [0012](0012-plugins-log-through-a-host-log-notification.md)                                                        | Plugins log through a host.log notification, with stderr as a fallback                                                              | accepted               |
| [0013](0013-replace-and-scrub-secrets-in-bodies-as-a-stream.md)                                                    | The proxy replaces & scrubs secrets in bodies, as a stream                                                                          | accepted               |
| [0014](0014-describe-the-protocol-in-a-top-level-object.md)                                                        | Describe transport, framing & serialization in a top-level protocol object                                                          | accepted               |
| [0015](0015-carry-trace-context-in-a-reserved-meta-parameter.md)                                                   | Carry trace context into plugins in a reserved _meta parameter                                                                      | accepted               |
| [0016](0016-describe-config-files-with-json-schema.md)                                                             | Describe config files with JSON Schema, as snake_case JSON or YAML                                                                  | accepted               |
| [0017](0017-reference-plugins-by-image-with-ranges-after-at.md)                                                    | Reference plugins by OCI image, with npm style ranges after `@`, pinned by a lock file                                              | accepted               |
| [0018](0018-keep-config-and-proxy-uncoupled.md)                                                                    | Keep doup_config & doup_proxy uncoupled, sharing only leaf modules                                                                  | accepted               |
| [0019](0019-drive-git-through-the-git-cli.md)                                                                      | Drive git through the git CLI                                                                                                       | accepted               |
| [0020](0020-keep-git-credentials-off-disk-and-out-of-arguments.md)                                                 | Keep git credentials off disk & out of process arguments                                                                            | accepted               |
| [0021](0021-generated-bindings-import-a-per-language-runtime-library.md)                                           | Generated bindings import a per-language runtime library                                                                            | accepted               |
| [0022](0022-map-json-schema-to-native-types-with-our-own-mapper.md)                                                | Map JSON Schema to native types with our own mapper, falling back to raw JSON                                                       | accepted               |
| [0023](0023-control-the-proxy-with-json-rpc-over-its-stdio.md)                                                     | Control the proxy with JSON-RPC over its stdio, described in extended OpenRPC                                                       | accepted               |
| [0024](0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md)                                   | Define the plugin interfaces in a lightweight `doup_plugin` module                                                                  | accepted               |
| [0025](0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)                                     | A plugin container serves one workspace, is configured by env vars & runs tools through `host.run`                                  | accepted               |
| [0026](0026-talk-to-github-through-its-rest-api-with-go-github.md)                                                 | Talk to GitHub through its REST API with go-github                                                                                  | accepted               |
| [0027](0027-discover-go-modules-natively-and-apply-with-the-go-toolchain.md)                                       | Discover Go modules natively and apply with the Go toolchain                                                                        | accepted               |
| [0028](0028-rewrite-go-imports-for-major-module-upgrades.md)                                                       | Rewrite Go imports for major module upgrades                                                                                        | accepted               |
| [0029](0029-talk-to-oci-registries-with-go-containerregistry.md)                                                   | Talk to OCI registries with go-containerregistry                                                                                    | accepted               |
| [0030](0030-report-progress-as-typed-events-apart-from-logs.md)                                                    | Report progress as typed events, apart from logs                                                                                    | accepted               |
| [0031](0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md)                                  | Log with slog & trace with OpenTelemetry, exported over OTLP HTTP or gRPC only when configured                                      | accepted               |
| [0032](0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)                                            | Support Linux as tier 1 & Windows & macOS as tier 2                                                                                 | accepted               |
| [0033](0033-release-every-artifact-under-one-version-published-by-merging-a-release-pr.md)                         | Release every artifact under one version, set at build time & published by merging a release PR                                     | superseded by ADR-0035 |
| [0034](0034-ship-a-node24-github-action-that-runs-the-doup-release-it-was-built-with.md)                           | Ship a node24 GitHub Action that runs the doup release it was built with, after verifying its provenance                            | accepted               |
| [0035](0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md) | Release every artifact under one version, set at build time & published by merging a release PR that also commits the GitHub Action | accepted               |
| [0036](0036-write-tool-versions-inline-in-github-actions-workflows.md)                                             | Write tool versions inline in GitHub Actions workflows                                                                              | accepted               |
| [0037](0037-keep-doups-own-caches-under-one-cache-dir-and-leave-images-to-the-container-runtime.md)                | Keep doup's own caches under one cache dir & leave images to the container runtime                                                  | accepted               |

## Open Questions

Decisions not yet made, to be settled (with the `adr` skill) & recorded here:

- None at the moment.
