---
status: accepted
date: 2026-12-17
decision-makers: Brad Jones
tags:
  - architecture
  - plugins
---

# Keep doup's own caches under one cache dir & leave images to the container runtime

## Context and Problem Statement

doup keeps things between runs. The original Rust doup kept two caches in its cache dir (`$DOUP_CACHE_DIR`, else the
OS's): the wasm plugins `wkg` downloaded & the proxy's responses, & `doup cache` showed & cleared both. Plugins are now
OCI images run by a container runtime ([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md),
[ADR-0004](0004-container-runtime-behind-a-strategy.md)), pulled into the runtime's own image store, while the proxy's
response cache is a dir on the host, bind mounted into the proxy's container. Which of these are doup's caches, that it
locates, reports on & clears, & where do they live?

## Decision Drivers

- A user must be able to find & empty what doup keeps, & move it, eg: onto a CI cache volume.
- doup must never delete something it doesn't own.
- Seeing or emptying doup's caches shouldn't need a container runtime.

## Considered Options

- doup's caches are dirs under one cache dir that doup owns; images are left to the container runtime
- doup's caches also cover the images doup pulled, listed & removed through the runtime strategy

## Decision Outcome

We chose option "doup's caches are dirs under one cache dir that doup owns; images are left to the container runtime",
because the runtime's image store is shared with everything else the user runs, & doup can't tell the images only it
uses from the ones the user also relies on (eg: `golang` tool images): pulled images carry their publisher's labels, not
doup's.

- doup's cache dir is `$DOUP_CACHE_DIR` when set, else `<os.UserCacheDir()>/doup`. Each cache is a named subdir of it,
  today only `proxy`, the proxy's response cache.
- Each cache is read & cleared on disk, by the host, without starting a container. The proxy's management interface
  keeps `cache.stats` & `cache.clear` for a proxy that is running
  ([ADR-0023](0023-control-the-proxy-with-json-rpc-over-its-stdio.md)).
- Anything else doup comes to keep between runs belongs in a new subdir of the cache dir, so `doup cache` finds it.
- Images are pruned with the runtime's own tools, eg: `docker image prune`, which `doup cache` points users at.

We rejected option "doup's caches also cover the images doup pulled", because removing an image could break the user's
own containers or force re-pulls of images they use daily, tracking which images doup alone pulled would need state of
its own that is out of date as soon as the user pulls the same image, & it ties `doup cache` to a reachable runtime.

### Consequences

- Good, because clearing a doup cache only ever deletes files doup wrote, in a dir doup owns.
- Good, because `doup cache` works with no container runtime installed or running.
- Good, because one env var moves everything doup keeps, eg: into a CI cache.
- Bad, because a user who wants back the disk space plugin images take must prune them through the runtime.

### Confirmation

`doup cache` lists exactly the subdirs of doup's cache dir it knows, & never calls the runtime strategy. Its tests run
without a container runtime.

## More Information

Recorded by the `add-doup-cache-command` OpenSpec change, which ports Rust's `doup cache`.
