# doup - How we got here

First what is doup? It a dependency updater bot inspired by:

- <https://github.com/dependabot/dependabot-core>
- <https://github.com/renovatebot/renovate>

But built on top of a plugin based system with extensibility in mind.

## Whats with the name?

- Do Up, as in doing up a house, ala: Renovate.
- `doup` is currently available at <https://crates.io/search?q=doup> & <https://www.npmjs.com/search?q=doup>
- `doup` is also super short to type and say.

## Prior Art

As the heading suggests this is not the first version of doup, there have been a few different attempts:

- **The original:** <https://github.com/brad-jones/doup>\
  Uses Rust with WASM/WASI plugins.

  - **Why did it fail?:** _(or rather why have I abandoned it, because it's actually working end to end)_
    - WASI still has a really immature feeling _(especially outside of Rust)_, needing to re-build the world inside WASM
      is a pain.
    - I needed to break out of the sandbox to run containers so I didn't feel like I was getting the full benefits of
      WASM anyway.
    - Rust compilation times _(especially on Windows)_, I was spending too much money on my [Avrea](https://avrea.com/)
      runners.
    - Cross compilation is convoluted, even with [cargo-zigbuild](https://github.com/rust-cross/cargo-zigbuild) - at
      this point why not just use Zig?
    - And of course the borrow checker pain _(it's a minor point as LLMs handle most of this of course - I am slowly
      getting used it)_.

- **A Zig Port:** <https://github.com/brad-jones/doup-zig>\
  Same idea as the Rust version but was built atop: [zwasm](https://github.com/zwasm/zwasm).

  - **Why did it fail?:**
    - Zig is an unstable language, this means:
      - Less packages to chosen from, again re-building the world with Zig is something I don't have the time or tokens
        for.
      - The packages that do exist often need patches because they target older versions of Zig.
    - But the deal breaker was that zwasm is missing a bunch of features we need. Details in
      [doup-zig/README.md](https://github.com/brad-jones/doup-zig/blob/master/README.md)

- **A Go Port:** <https://github.com/brad-jones/doup-go>\
  I had initially wanted to build with Go, I know Go already but [wazero](https://github.com/wazero/wazero) was lacking
  WASI P2/P3 support, so thats why I went with Rust initially but then I noticed
  [wazy](https://github.com/samyfodil/wazy) pop up overnight so I tried that. To wazy's credit it ran my doup rust
  plugins basically out of the box.

  - **Why did it fail?:**
    - Remember what I said about WASI being really immature outside of the Rust ecosystem, well that bites here. I don't
      mind so much if the host has to have interesting workarounds but the plugins need to be simple and easy to write.
      In Rust you get that thanks the wit bindgen macros doing most of the heavy lifting but outside of Rust no one
      really truly provides native WASI P3 support. Ok fine moonbit did but I'm not sure I'm ready to bet doup on a
      language such as Moonbit that has been around for 5 minutes (relatively speaking).

- **A TypeScript (on Bun) Port:** <https://github.com/brad-jones/doup-bun>\
  This is where we took a completely different path, no WASM or WASI. Instead we put plugins inside containers and
  communicated with them with JSON-RPC 2.0 over stdio.

  - **Why did it fail?:**
    - Actually I'm not sure that it did fail, it provides the basis for what this _"final version"_ of doup will be
      built on.
    - Having said that, ultimately I elected not to continue with this version because I didn't want to get caught out
      by another Deno like situation, where I wake up one morning and Anthropic has announced they deleted Bun because
      Claude now just emits assembly for them or something crazy.

## Where to next

This repo (<https://github.com/brad-jones/doup-openspec>) is hopefully going to be the last & final version of doup that
we build. If it is successful we will move it back to it's rightful home at `brad-jones/doup` & the Rust version will be
renamed to `brad-jones/doup-rs` & archived along with the rest of the experiments.

As per the name of this repo we will be using [OpenSpec](https://openspec.dev/) from the start in a hope to provide a
decent amount of structure and organization to the whole solution.

We are beyond experimentation & proof of concepts now, we know pretty well what we want to build thats why I figure
OpenSpec will help us accelerate the build, of course in this AI Agentic world we now live in I do not plan on writing
much, if any code at all.

### High Level Plan

Consider these my rough notes that we will get OpenSpec to help build into a set of well defined specs.

> Some of these sections are really decision records as opposed to specs. They have been recorded as
> [MADR](https://github.com/adr/madr) ADRs in [docs/decisions](decisions/README.md) to complement OpenSpec, see
> [ADR-0000](decisions/0000-record-decisions-with-madr-alongside-openspec.md). The `adr` skill in our apm harness
> manages them.

#### Primary Tech Stack: Go

- The host of doup will be built with Go.
- It's a language I am already familiar with.
- It's garbage collected so no need to worry about ownership. And a use case like doup will never run into any perf
  bottlenecks due to GC pauses.
- It's mature, many libraries to choose from, no need to re-build the world.
- Go probably has the best support for containers, given most container tooling is built with it.
- Go is not going anywhere anytime soon and will be around for years to come.

_The basic Go workspace has already been setup & ported from what we did in
[brad-jones/doup-go](https://github.com/brad-jones/doup-go). Modules like doupconfig, doupgit, doupcontainer & doupproxy
are not wasted work & will serve as a good starting point, if not copying almost as is._

##### CLI tech

The main doup CLI - `./projects/doup_cli/cmd/main.go` - should be built using [cobra](https://cobra.dev/) &
[fang](https://github.com/charmbracelet/fang) to produce are really polished & ergonomic terminal experience.

All of the commands from the original Rust version of doup are in scope, see:
<https://github.com/brad-jones/doup/tree/master/projects/cli/src/commands>

##### Logging

I imagine some sort of OTel based solution that replaces Rust's `tracing`.

This will need some exploration. see: <https://cobra.dev/docs/how-to-guides/context-and-tracing/>

#### Guest Plugin Architecture

- Guests will be OCI containers that communicate using JSON-RPC 2.0 over stdio _(just like we did in
  [doup-bun](https://github.com/brad-jones/doup-bun))_.
- JSON-RPC is super simple with a low barrier to entry, any language can support it easily. Unlike other protocols, say
  gRPC, that have traditionally taken longer for broader support.
- OCI containers are well understood and ubiquitous at this point, unlike WASM/WASI.
- Plugins can literally be built with off the shelf tooling like `docker build/push`.
- Official doup plugins will be built using Go, compiled to static binaries and put into scratch images.
- But there will be no hard rule about what language a plugin can be implemented in, the interface is the OCI image &
  JSON-RPC messages.

##### Go Linux Sandboxes

Checkout: <https://github.com/goccy/go-linux>

While I am not yet prepared to bet doup on this technology alone, it opens up some really interesting possibilities...

When we build this version of doup it should most certainly have a "doup_container" abstraction layer, not unlike
<https://github.com/brad-jones/doup-go/tree/master/projects/doup_container>, but this time it would employ the strategy
pattern defaulting to the normal docker daemon but also having an implementation backed by `goccy/go-linux`.

##### No more wkg

Without WASI, `wkg` goes away too, plugins will just use normal OCI references.

```yaml
platform:
  use: my-custom.registry.com/foo/bar:latest
```

That said, like [doup-bun](https://github.com/brad-jones/doup-bun) we will offer a convenience feature where we accept a
semver version constraint _(following npm semantics)_.

```yaml
platform:
  use: my-custom.registry.com/foo/bar:^1.2.3
```

And then our lockfile, which would again be similar to [doup-bun](https://github.com/brad-jones/doup-bun), would store
the sha256 of the image & resolve `^1.2.3` to an actual tag.

> We should continue to make official doup plugins easy to use, instead of having to use the full OCI image ref of say
> `use: ghcr.io/brad-jones/doup-openspec/ecosystem-bun:latest`, one would be able to just specify `use: bun` and doup
> would resolve the full image ref.

##### Script Plugins

In addition to supporting OCI images refs as above, we will also support script based plugins.

```yaml
ecosystems:
  - use: ./.doup/ecosystems/apm.{ts,py,etc}
```

These script based plugins would just accept any valid local file path _(`.doup` is not nessarily treated in any special
way but just a convention)_.

The doup host would mount these scripts into an appropriate container. eg: `oven/bun:latest` or `astral/uv:latest`.

We would only support scripts that have package metadata embedded in them.

- <https://bun.com/docs/runtime/auto-install>
- <https://docs.astral.sh/uv/guides/scripts/#declaring-script-dependencies>

The purpose of these plugins is to provide a cheaper, lower entry barrier for those bespoke occasions, the type of thing
you might have used [Renovates Custom Regex](https://docs.renovatebot.com/modules/manager/regex/) for.

> We do not expect these scripts to have to worry about low level JSON-RPC details, we will build SDKs for each language
> that we officially support to make implementing a plugin really easy _(eg: a plugin author would just implement an
> abstract base class or similar)_.

#### The Proxy

Yes this new version of doup will employ a proxy so that plugins never see real secret values. It will work similarly to
[doup-bun](https://github.com/brad-jones/doup-bun). That is we start a single proxy and all plugins share it but in such
a way that one plugin can never see the secrets of another - **THIS IS CRITICAL!**

I believe we managed to achieve that in the bun port but we should explore the architecture and double check before
committing. If we find we can not make it safe, happy to revert to having one sidecar proxy per plugin, like we did in
the [original Rust version of doup](https://github.com/brad-jones/doup).

Obviously there will be no need to provide an "in-process" library given we are not using WASI. So the new proxy is just
an executable app wrapped in an OCI image.

#### Formal Plugin Spec

WIT came with WASI, we need something to replace it.

- **Keep using WIT:** And just build generators that create bindings for JSON-RPC, an option perhaps but feels clunky &
  confusing, people will assume WASI is still used somewhere when it is not.

- **[OpenRPC](https://www.open-rpc.org/):** As used by [doup-bun](https://github.com/brad-jones/doup-bun) is an option.
  - I feel this standard does not have the greatest industry adoption. Two popular widely used JSON-RPC based protocols,
    MCP & LSP do not use it.
  - Most of it's repo's and tooling appear unmaintained. _(although noted that the spec it's self seems alive with an
    update as recently as [10 months ago](https://github.com/open-rpc/spec/releases/tag/v1.4.1))_.
  - And the OpenRPC spec has no formal way to describe the bi-directional nature of JSON-RPC. ie: Where do we put the
    host methods? The bun version of doup used tags as a workaround.

- **[AsyncAPI](https://www.asyncapi.com/):**
  - Because it has the concept of channels it can accurately describe both host & guest aspects but it is clearly geared
    around events rather than RPCs.
  - Would need 2 documents, one for the host and for the guest. Although perhaps we could get clever and derive the
    other going against their advice.

- **[Smithy](https://smithy.io/):**
  - Has protocol traits, maybe useful?

- **[TypeSpec](https://typespec.io/):**
  - No real JSON-RPC support at all, despite it being something they originally wanted to target. see:
    [microsoft/typespec#3257](https://github.com/microsoft/typespec/discussions/3257)

- **[Protobuf](https://protobuf.dev/):**
  - Nothing targeting JSON-RPC would need to build custom stuff to make it work.

Out of all these options OpenRPC probably fits best but I want to make some tweaks to it.

##### OpenRPC with tweaks

First we would say Yaml is allowed (& preferred) because humans read it better than json. And machines can easily
convert it to JSON if needed or otherwise just deserialize YAML directly.

And then instead of a single `methods` list we have 2 lists: `imports` & `exports`. This borrows the terminology from
WIT & allows the spec to formally describe methods that the host & guest both provide to one another.

We also need to capture details like the transport being stdio & what the message framing is. eg: content-length or
lines. Future planning, it would also be nice if the spec could support other serialization strategies beyond JSON. eg:
[msgpack](https://msgpack.org/), [flatbuffers](https://github.com/google/flatbuffers), etc.

The rest of the spec is just OpenRPC + JSON Schema _(with support for latest version `draft-2020-12`)_.

Something like this:

```yaml
# It's breaking change. Hence v2.
# I guess we fork the spec & propose this as a new version.
# Or we come up with a completely new name and publish it as an alternative standard.
# Initially though lets just create ./projects/doup_openrpc and put the new standard in there.
openrpc: "2.0.0"
info:
  version: "0.1.0"
  title: Doup Ecosystem Plugin Interface"
  description: |
    The JSON-RPC interface of an ecosystem plugin, which discovers the
    dependencies of a workspace, looks up their new versions & updates them.
    An ecosystem plugin is built as a JSON-RPC server that runs in its own
    container & is called by the doup host, it may call back into the host's
    `host.*` methods.
  license:
    name: MIT
    url: https://opensource.org/license/mit

# I'm less sure about this, needs some exploration, somewhere we need capture details like.
# OpenRpc already has a servers block so maybe this information belongs in there somehow?
protocol:
  transport: stdio
  serialization: json | bson | msgpack | flatbuffers
  framing: content-length | lines | none

imports:
  - name: host.version
    summary: Returns the version of the host.
    description: Implemented by the host, called by the plugin.
    paramStructure: by-name
    params: []
    result:
      name: version
      description: The version of the doup host.
      schema:
        title: Host version
        description: The version of the doup host.
        type: string
    errors: []
    examples:
      - name: hostVersionExample
        description: Asks the host for its version.
        params: []
        result:
        name: version
        value: 0.1.7
exports:
  - name: discoverDeps
    summary: Discovers the dependencies in the current workspace.
    description: Returns a list of dependencies discovered in the current workspace.
    tags:
      - $ref: "#/components/tags/Plugin"
    paramStructure: by-name
    params: []
    result:
      name: dependencies
      description: Every dependency found in the workspace.
      schema:
        $ref: "#/components/schemas/Dependencies"
    errors:
      - $ref: "#/components/errors/InvalidConfig"
      - $ref: "#/components/errors/InvalidWorkspace"
      - $ref: "#/components/errors/Io"
      - $ref: "#/components/errors/Other"
    examples:
      - name: discoverDepsExample
        description: A workspace with a single dependency, declared once.
        params: []
        result:
          name: dependencies
          value:
            - name: serde
              registry: null
              occurrences:
                - manifestPath: Cargo.toml
                  lockPath: Cargo.lock
                  currentVersion: 1.0.100
                  lockedVersion: 1.0.100
              currentVersion: 1.0.100
```

##### Bindings Generator

We need a new project, perhaps `doup_openrpc_binder`, written in Go.

It can read our modified OpenRPC specs and create bindings in the different languages that we will provide official
support for.

- Go is first of course, the bindings should wrap
  [github.com/sourcegraph/jsonrpc2](https://github.com/sourcegraph/jsonrpc2).

- Followed by TypeScript, the bindings should wrap [vscode-jsonrpc](https://www.npmjs.com/package/vscode-jsonrpc)

- And Python last, perhaps using [github.com/riga/jsonrpyc](https://github.com/riga/jsonrpyc).
  - I also note this lib exists: <https://gitlab.com/mburkard/openrpc>
  - I am not super familiar with Python so will need help exploring options.

It will be important that all JSON-RPC libs that we choose can support the same framing, which I think would be
Content-Length framing.
