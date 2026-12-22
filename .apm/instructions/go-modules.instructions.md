---
description: The custom layout every Go module under projects/ must follow.
applyTo: "projects/**,go.work"
---

### Go Module Layout

This is a monorepo of Go modules managed with a root `go.work`. Our module layout is deliberately **not** the standard
Go layout. When a new Go module is needed, copy this pattern:

```text
projects/<project_name>/
├── go.mod          # module <git_origin>/projects/<project_name>
├── lib.go          # the public API, re-exported from src
├── README.md       # docs for humans & agents
├── src/
│   ├── <thing>.go         # the actual implementation
│   └── <thing>_test.go    # unit tests, next to the code they test
├── gen/            # OPTIONAL, ALL generated code (eg: bindings) lives here
│   └── <kind>/     # optional grouping by type of generated code
├── cmd/            # OPTIONAL, only for projects that ship an executable
│   └── main.go     # package main, a thin entrypoint
├── bin/            # OPTIONAL, build output of executables (gitignored)
│   └── <project_name>-<os>-<arch>
└── tests/          # OPTIONAL
    ├── go.mod      # module <git_origin>/projects/<project_name>/tests
    ├── *_test.go   # integration tests, pure & cached
    └── e2e/        # OPTIONAL, end to end tests, impure & never cached
        └── *_test.go
```

_Where `<git_origin>` is something like github.com/owner/repo._

There are three kinds of project. All of them follow the rules below unless a rule says otherwise.

- **Library**: `lib.go` + `src/`, no `cmd/`. The default.
- **Library with an executable**: `lib.go` + `src/` + `cmd/`. The executable is a thin wrapper over the public API.
- **Executable only**: just `cmd/` (no `lib.go`, no `src/`). For applications that nothing else imports. See
  [Executable projects](#executable-projects).

#### Rules

- **One module per project.** Each `projects/<project_name>/` has its own `go.mod`. The module path mirrors the
  directory path, rooted at `<git_origin>`.
- **Official plugins are projects too, grouped by kind.** They live at `projects/doup_plugins/<kind>/<name>/` (eg:
  `projects/doup_plugins/ecosystem/go`), each following this layout with a `plugin.yaml` beside its `Dockerfile`.
  `projects/doup_plugins/` itself is only a directory of them, not a module. Their binaries keep the
  `doup_<kind>_<name>` names. See `projects/doup_plugins/README.md`.
- Where possible `<project_name>` should be a single word. Otherwise directory names are `snake_case`. But the package
  name is still a single work, eg: `package snakecase`.
- **`lib.go` is the public API.** It lives at the module root, it contains _only_ re-exports of what needs to be public
  from `src` (or from `gen`, see [Generated code](#generated-code)). Types are re-exported as aliases (`type Foo =
  src.Foo`) & functions as thin wrappers that delegate to `src`. Nothing else belongs here, no logic.
- **`src/` is the implementation.** It is always `package src` and holds all the real code, split into focused files
  named after what they contain. Consumers import the module root, never `src` directly. Anything not re-exported from
  `lib.go` is private to the module.
- **Generated code lives in `gen/`.** See [Generated code](#generated-code).
- **Unit tests** go in `src/<thing>_test.go`, alongside the file they test, in `package src`. They must not need
  external resources.
- **Integration & end to end tests** go in `tests/`, which is its own module with its own `go.mod`
  (`.../projects/<project_name>/tests`). Tests here consume the module through its public API (`lib.go`) only. They come
  in two kinds, told apart by where they live:
  - **Integration tests** are the `package tests` files at the root of `tests/` (& any package outside `e2e/`). They are
    black box but pure: in process, temp dirs, local `httptest` servers, a `git` CLI against local repos. Go caches
    their results like unit tests (`task test:integration`).
  - **End to end tests** are the `package e2e` files in `tests/e2e/`. A test goes here if it needs a docker daemon, the
    public network (or live credentials), or a binary built from the source tree with `go build` & run, as Go's test
    cache can't see any of those & would serve stale passes. They always run with `-count=1` (`task test:e2e`), & are
    slow, so they run at the end of a big change rather than on every save.
- **`tests/` is optional.** Only add it when a project actually has integration or end to end tests. Do not create an
  empty one.
- **`README.md` is the docs.** One per project, written for humans and agents alike: what the module is for, how to use
  its public API and any non-obvious behavior.
- **Register every module in `go.work`.** Add the module _and_ its `tests` module (if it has one) to the `use` block:

  ```text
  use (
  	./projects/<project_name>
  	./projects/<project_name>/tests
  )
  ```

  Prefer `go work use ./projects/<project_name>` (and `.../tests`) over editing the file by hand.

#### Executable projects

A project that builds an executable keeps it in `cmd/`, which is a plain directory of `package main` inside the
project's module, **not** a separate module (no `cmd/go.mod`). It is installable as `go install
<git_origin>/projects/<project_name>/cmd@latest`.

- **`cmd/main.go` is optional.** Only add `cmd/` when the project ships an executable.
- **Library with an executable.** Keep `cmd/main.go` thin: parse flags & args, call the module's public API (import the
  module root, never `src`) and map the result to output & an exit code. No real logic belongs here, it goes in `src` &
  is re-exported from `lib.go` so it stays reusable and unit testable.
- **Executable only.** When nothing needs to import the code, skip `lib.go` and `src/` entirely. The implementation then
  lives in `cmd/`, as `package main`, split into focused files named after what they contain (`cmd/main.go` stays the
  entrypoint). Do not create an empty `lib.go` or `src/` "just in case". If another module later needs the code, promote
  it: move the implementation into `src/`, add `lib.go`, and thin out `cmd/`.
- **Unit tests** for an executable-only project go in `cmd/<thing>_test.go`, in `package main`, alongside the file they
  test. They must not need external resources.
- **Integration & end to end tests** for an executable are still in `tests/`, in its own module. Since a `main` package
  can't be imported, build the binary (eg: `go build -o <tmp> ../../cmd`) or `go run` it and drive it as a subprocess.
  That makes them end to end tests, so they live in `tests/e2e/`. Library projects with an executable should still test
  the library through its public API.
- **Naming.** The binary is named after the project (`<project_name>`). Name the output explicitly when building (`go
  build -o <name> ./cmd`) as `go build` would otherwise name it `cmd`.
- **Every executable project MUST have a `build` task** in its own `Taskfile.yaml`, run as `task build` inside the
  project & as `task <project>:build` from the root (eg: `task cli:build` for `projects/doup_cli`), that produces its
  binary. If the project has generated code, the build task MUST depend on its `generate` task (see
  [Generated code](#generated-code)). Include the Taskfile in the root `Taskfile.yaml` & wire its `<project>:build` into
  the top level `build` task, so `task build` builds all executable projects. Adding an executable project means doing
  both, otherwise `task build` silently skips it. The build must work with `CGO_ENABLED=0`. **The exception is the
  official plugins**, which have no tasks of their own: `projects/doup_plugins/Taskfile.yaml` builds all of them from
  their `plugin.yaml` (`task plugins:compile:plugin PLUGIN=<kind>/<name>`, & `task plugins:compile` for all, which `task
  build` runs, with `plugins:build:image` & `plugins:build` for their images), so adding a plugin edits no Taskfile.
- **Cross compile by default.** Because the build is CGO free, every executable project's `build` task builds for all of
  these platforms (`GOOS`-`GOARCH`), unless the project's README documents why it ships fewer:
  - `linux-amd64`
  - `linux-arm64`
  - `darwin-amd64`
  - `darwin-arm64`
  - `windows-amd64`
  - `windows-arm64`

  Write the binaries to the project's own `projects/<project_name>/bin/` directory (never a `bin/` at the repo root),
  named `<project_name>-<os>-<arch>` (with a `.exe` suffix for windows), eg:
  `projects/<project_name>/bin/<project_name>-linux-amd64` &
  `projects/<project_name>/bin/<project_name>-windows-arm64.exe`. A project that can't build for a platform (eg: it
  needs an OS specific API) must still build for the rest & say so in its README.
- **README.md** should document the command (usage, flags, exit codes) and, for a library with an executable, the public
  API too.
- Everything else is unchanged: one `go.mod` per project, register the module (and `tests`) in `go.work`, and keep it
  tidy & CGO free.

#### Generated code

Any code produced by a generator (eg: bindings, protobuf/OpenAPI clients, mocks, stringers) is housed in `gen/`, at the
project root, and nowhere else. Generated code is never mixed into `src/`, `cmd/` or `lib.go`.

- **One home, organised inside.** When there are several types of generated code, group them in subdirectories of `gen/`
  named after what they are (eg: `gen/bindings/`, `gen/openapi/`, `gen/mocks/`). Everything still lives under `gen/`.
- **Part of the module.** `gen/` is plain packages inside the project's module, **not** a separate module (no
  `gen/go.mod`). Each directory is its own package, named in a single lowercase word after its directory.
- **Never edit by hand.** Generated files carry the standard `// Code generated ... DO NOT EDIT.` header. Change the
  generator or its input and regenerate instead. Commit the generated output so the module builds without running the
  generator.
- **How it is consumed depends on the module's design:**
  - **Internal use (the default).** Code in `src/` imports `gen/...` and uses it as a matter of course while doing its
    work. `lib.go` does not expose it.
  - **Part of the public API.** When the design calls for it, `lib.go` re-exports the needed `gen` types (as aliases)
    and functions (as thin wrappers), exactly as it does for `src`. Consumers still import only the module root, never
    `gen` directly.
  - In an executable-only project, `cmd/` imports `gen/...` directly.
- **No logic in `gen/`.** Hand written code that wraps or adapts generated code belongs in `src/` (or `cmd/` for an
  executable-only project).
- **Unit tests** are not written for generated code, test the `src/` code that uses it.
- **Generation MUST be a task.** All generated code MUST be re-generatable by a Taskfile task (a `generate` task in the
  project's `Taskfile.yaml`, eg: `task <project>:generate`). The task may do the actual work however is appropriate:
  calling other commands, a script in `scripts/` (see the task runner instructions) or `go generate`. But it MUST be
  callable as a task so that the module's build task(s) can depend on it and the output never goes stale. Declare the
  generator's inputs as `sources:` and `gen/` as `generates:`, so the task is skipped when nothing changed. Generation
  must be deterministic, re-running it on unchanged inputs must produce no diff.
- **Document the generator.** Say in the project's `README.md` which task regenerates `gen/` & what its inputs are.

#### Why `go.work` registration matters

The Taskfile discovers modules by reading `go.work` (`go work edit -json`). `task lint` lints every registered module (&
checks each is tidy), `task tidy` tidies them all, `task test:unit` tests every module whose path does _not_ end in
`/tests`, and `task test:integration` & `task test:e2e` test only those that do (the latter only their `e2e/` directory,
the former everything else). An unregistered module is silently skipped by all of them.

#### Creating a new module

Run these from the repo root (prefix with `pixi run --` as usual):

```bash
mkdir -p projects/<project_name>/src
cd projects/<project_name> && go mod init <git_origin>/projects/<project_name> && cd -
go work use ./projects/<project_name>
# only if integration/e2e tests are needed:
mkdir -p projects/<project_name>/tests
cd projects/<project_name>/tests && go mod init <git_origin>/projects/<project_name>/tests && cd -
go work use ./projects/<project_name>/tests
```

For an executable-only project, create `cmd/` instead of `src/` (`mkdir -p projects/<project_name>/cmd`). For a library
with an executable, create both. Only if the project has generated code, also `mkdir -p projects/<project_name>/gen`.

Then add `src/*.go` (+ unit tests), `lib.go`, `cmd/main.go` (executables only) and `README.md`, run `task tidy` (see the
instructions on keeping every module tidy on its own), and verify with `task lint` and `task test`.
