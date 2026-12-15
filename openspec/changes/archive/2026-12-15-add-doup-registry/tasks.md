# Tasks

## 1. Module & dependencies

- [x] 1.1 Create `projects/doup_registry` as a library (`go mod init
      github.com/brad-jones/doup-openspec/projects/doup_registry`, with `lib.go` & `src/`) & its tests module
      `projects/doup_registry/tests` (requiring `doup_registry` through a `replace ../`), & register both with `go work
      use`, per design D1. `go get github.com/google/go-containerregistry@v0.22.1` & `github.com/docker/go-sdk/config`
      at the version `doup_sandbox` uses, plus OpenTelemetry, then run `pixi run -- task tidy`. Verify `go work edit
      -json` lists both modules & `pixi run -- task lint`'s tidy check passes for every module.

## 2. Client, references & errors (`registry/images`)

- [x] 2.1 Add `src/errors.go` with `InvalidReferenceError`, `UnauthorizedError`, `NotFoundError` & `RequestError`, each
      holding `Repository`, `Tag` & the cause, & the mapping from go-containerregistry's `*transport.Error` (`401`/`403`
      to unauthorized, `404`/`NAME_UNKNOWN`/`MANIFEST_UNKNOWN` to not found, the rest to `RequestError`) & from a done
      `ctx`, per design D6. Verify unit tests cover each mapping, that `errors.Is(err, context.Canceled)` holds for a
      cancelled call, & that `UnauthorizedError`'s message says the repository may not exist or may not be public &
      names `docker login`.
- [x] 2.2 Add `src/reference.go`: parse a repository (rejecting a tag or digest) & a `repository:tag` with strict
      validation, failing with `InvalidReferenceError` before any request, per design D4. Verify unit tests cover
      `localhost:5000/acme/doup-npm`, `docker.io/library/busybox` & `docker.io/busybox` (both Docker Hub's
      `library/busybox`), a repository with a tag, one with a digest & the tag `^1.2`.
- [x] 2.3 Add `src/transport.go`: the `RoundTripper` that refuses any `http://` request whose host isn't `localhost` or
      a loopback IP, without sending it, wrapping `remote.DefaultTransport`, per design D5. Verify unit tests over a
      recording transport: `https://*`, `http://localhost:5000`, `http://127.0.0.1:5000` & `http://[::1]:5000` are sent,
      & `http://10.0.0.5:5000` & `http://registry.localhost` are refused & never reach the recorder.
- [x] 2.4 Add `src/client.go` with `Options` (`Logger`, `UserAgent`), `New` & a `Client` holding one `remote.Puller`
      built with the keychain (a stub until 3.1), the guarded transport, the user agent & default retries, & with an
      unexported option for fast retries in tests, per design D1 & D3. Add `ListTags` (`Puller.List`, `nil` becomes
      empty) & `Resolve` (`Head`, falling back to `Get` when `HEAD` fails without an HTTP status), per design D4.
      Re-export the API & errors from `lib.go`. Verify unit tests against go-containerregistry's in-memory registry
      under `httptest` cover every `registry/images` scenario that doesn't need the network: 2,500 tags over pages (with
      a `Link` header added), no tags, a multi-platform index's digest, a single manifest's digest, a manifest without
      `Docker-Content-Digest` on `HEAD` & `GET` (the `sha256` of its bytes), a missing tag, an unreachable registry,
      `503` once then success, & a cancelled call. Also verify `CGO_ENABLED=0 go build ./...` passes.
- [x] 2.5 Add `src/telemetry.go`: the `registry.list_tags` & `registry.resolve` spans with their attributes, the error &
      error status on failure, & one debug record per call, per design D7. Verify unit tests with an in-memory span
      exporter & a capturing `slog` handler cover a successful list, a successful resolve & a failed resolve.

## 3. Authentication (`registry/auth`)

- [x] 3.1 Add `src/keychain.go`: an `authn.Keychain` that loads the docker config once per client & resolves each
      registry with `AuthConfigForHostname`, mapping every outcome of design D2's table, & wire it into `New` in place
      of the stub. Never use `authn.DefaultKeychain`. Verify unit tests through the unexported seam taking a loaded
      config cover: no config, no credentials, a failing lookup (anonymous, one warning naming the registry), found
      credentials (every field mapped), & `index.docker.io` finding credentials stored under
      `https://index.docker.io/v1/`.
- [x] 3.2 Prove authentication reuse & secrecy against an `httptest` registry with a bearer challenge & a token service
      that counts token requests, can fail once & requires a password, per design D3 & D8. Verify unit tests cover:
      listing tags then resolving three tags asks for one token; the token scope is `pull` on that repository only; a
      token failure then a retry authenticates again & succeeds; ten concurrent resolves on one client all succeed under
      `-race`; & a refused password appears in neither the error chain, the captured logs nor the recorded spans.

## 4. Integration tests & docs

- [x] 4.1 In `projects/doup_registry/tests`, prove credentials end to end, per design D8: a temp `DOCKER_CONFIG` whose
      `credHelpers` names a fake `docker-credential-*` script put on `PATH`, & one with a base64 `auth` in `auths`,
      against a local registry requiring them (Docker Hub's legacy `https://index.docker.io/v1/` name can only be served
      by Docker Hub, so it is proven by 3.1's keychain test); no credentials failing as unauthorized; a `credHelpers`
      entry naming a helper that isn't installed, against a public local registry, listing anonymously with a warning; &
      a `DOCKER_CONFIG` naming a dir that doesn't exist, listing anonymously without one. Verify `cd
      projects/doup_registry/tests && pixi run -- go test -race -count=1 ./...` passes.
- [x] 4.2 Add the network tests, skipped with `go test -short`, per design D8: anonymously list & resolve
      `ghcr.io/oras-project/oras` & `docker.io/library/busybox:stable`, checking each digest is an image index's by
      fetching its manifest's media type; & list a repository that doesn't exist on ghcr.io, getting
      `*UnauthorizedError`. Verify they pass with network access & are skipped with `-short`.
- [x] 4.3 Write `projects/doup_registry/README.md`: what the module is for (`doup lock` only, host side), the API with a
      usage example, repository naming & Docker Hub, which digest `Resolve` gives & the `GET` fallback, credentials &
      the anonymous fallback, reusing one client per run & concurrency, the plain HTTP rule, the errors table,
      telemetry, & how to run the tests. Verify `pixi run -- dprint check projects/doup_registry/README.md` passes & its
      usage example compiles as an `Example` in `tests/example_test.go`.

## 5. Verification & decision

- [x] 5.1 Run `pixi run -- task lint`, `pixi run -- task test:unit` & `pixi run -- task test:integration`, &
      `CGO_ENABLED=0 go build ./...` in `projects/doup_registry`. Verify every one passes & every `registry/*` scenario
      has a test.
- [x] 5.2 Accept ADR-0029 with the `adr` skill: set its status to `accepted` & today's date, record in More Information
      what confirmed it (the module imports go-containerregistry & `docker/go-sdk/config`, never
      `authn.DefaultKeychain`, & the unit & network tests pass), & update its row in `docs/decisions/README.md`. Verify
      `pixi run -- dprint check docs/decisions/*.md` passes.

## Workflow follow-up

- Verify the change with `openspec-verify-change`, then archive it.
- The next change, `doup_core`, joins this module with `doup_config` to implement `doup lock`.
