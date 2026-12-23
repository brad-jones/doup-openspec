---
status: accepted
date: 2026-12-16
decision-makers: Brad Jones
tags:
  - architecture
  - ci
  - platforms
---

# Support Linux as tier 1 & Windows & macOS as tier 2

## Context and Problem Statement

doup cross-compiles for six platforms: `linux`, `darwin` & `windows`, each on `amd64` & `arm64`. Its main job, `doup
update`, runs plugins & the proxy as Linux containers ([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md),
[ADR-0004](0004-container-runtime-behind-a-strategy.md)). So that job needs a Docker daemon that runs Linux containers.

CI runs on standard GitHub-hosted runners. Of these, only the Linux runners can run Linux containers. The Windows
runners have Docker in Windows-container mode, so `docker info` succeeds but a Linux `FROM scratch` image fails to build
or run. The macOS runners have no Docker, & the arm64 ones can't run the nested virtualization that colima or similar
would need. Today, under `CI`, the Docker dependent integration tests fail rather than skip when there is no daemon.

Which platforms does doup promise to work on, & how much of each does CI test?

## Decision Drivers

- `doup update` is mostly run as a bot, in CI or on a server, & those are almost always Linux.
- Developers run doup on their own machines too, eg: the planned `init`, `add` & `remove` commands that edit config.
- Every platform's native code (eg: the ssh-agent over a Windows named pipe, signals) should be tested on that OS.
- CI uses standard GitHub runners only, with no paid runners for now.
- A test that's meant to run in CI must not pass by silently skipping.

## Considered Options

- Tier 1 Linux, tier 2 Windows & macOS, with Docker tests only on Linux
- Equal support on every platform, with Docker installed or emulated on every runner
- Linux only

## Decision Outcome

We chose "Tier 1 Linux, tier 2 Windows & macOS, with Docker tests only on Linux":

- **Tier 1: Linux**, on `amd64` & `arm64`. This is the primary platform. Every test runs in CI on both architectures,
  including every Docker dependent integration test. A failure here is a bug that blocks a release.
- **Tier 2: Windows & macOS.** These are best effort. CI runs what it easily can, on a native runner: a smoke test of
  every released binary, plus the integration tests that don't need Docker on `windows-amd64` & `darwin-arm64`. That
  covers what a developer runs locally (eg: future config commands) & native code such as named pipes. `doup update` is
  expected to work wherever a Linux container daemon is available (eg: Docker Desktop), but CI doesn't test it there.

A runner says it has no usable Docker by setting `DOUP_TEST_DOCKER=false`. Then the Docker dependent tests skip & `task
test:e2e` builds no images. When unset, those tests keep failing under `CI` if there's no daemon, so they can't silently
skip on Linux.

We rejected "Equal support on every platform", because standard GitHub runners can't run Linux containers on Windows or
macOS. Faking it with remote daemons or paid runners would cost money & complexity, for a job that mostly runs on Linux.

We rejected "Linux only", because developers on Windows & macOS are real users of doup's local commands. Their native
code paths would go untested.

### Consequences

- Good, because CI is honest: everything tier 1 promises is tested on every push, & nothing skips by accident.
- Good, because Windows & macOS native code still runs on its own OS in CI.
- Bad, because a bug in `doup update` that only shows on Windows or macOS with Docker Desktop won't be caught by CI.
- Bad, because `windows-arm64` & `darwin-amd64` get a smoke test only, since pixi has no environment for them.
- Neutral, because only `-race` needs cgo, so it runs on Linux only. Windows & macOS test without it.

### Confirmation

The matrix in `.github/workflows/ci-cd.yaml` is the fitness function: Linux rows run the full suite, & the other rows
set `DOUP_TEST_DOCKER=false`. `.github/workflows/checks.yaml`'s full tier, which the merge queue
(`.github/workflows/merge-queue.yaml`) runs for every pull request before it merges, runs the same rows, less the smoke
test only `windows-arm64` & `darwin-amd64`. A pull request push runs only its fast tier, see
[ADR-0058](0058-run-fast-checks-on-every-pull-request-push-and-the-end-to-end-matrix-only-in-the-merge-queue.md).

## More Information

Revisit this if paid runners (eg: avrea) or GitHub-hosted runners can run Linux containers on Windows or macOS, or if
real usage shows `doup update` is commonly run on those platforms.

Accepted on 2026-12-16, once `add-release-pipeline`'s CI passed on every runner of its test matrix, the first time the
integration tests ran on Windows & macOS. Getting there took only test fixes (paths, `.exe` names, macOS's `/var`
symlink & socket path limit, `chmod` on Windows), & on Windows, temp files on the checkout's drive. The Linux legs on
both architectures ran every Docker test, with nothing skipped.
