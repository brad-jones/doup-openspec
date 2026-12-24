# doup_git

The git operations doup needs, behind one small API, so the rest of doup never deals with git itself. It shells out to
the `git` executable, see [ADR-0019](../../docs/decisions/0019-drive-git-through-the-git-cli.md).

It is ported from [doup-go's `doup_git`](https://github.com/brad-jones/doup-go/tree/master/projects/doup_git), whose
README also records how it differs from the original Rust crate.

## Requirements

- `git` **2.31 or newer** on `PATH` (for `GIT_CONFIG_COUNT`), failing with `ErrGitNotInstalled` without it.
- For `SSHAuth`, an OpenSSH `ssh` client on `PATH`, or on Windows, Windows' own OpenSSH at
  `%SystemRoot%\System32\OpenSSH\ssh.exe`, failing with an `SSHNotFoundError` without it.
- The module must keep building with `CGO_ENABLED=0`, so doup cross-compiles easily: never add a dependency that needs
  cgo (or stdlib packages that use it by default, eg: `os/user`). Tests may use cgo (eg: `-race`).

## Usage

```go
import doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"

func update(ctx context.Context, token string, sum []byte) error {
	repo, err := doupgit.Clone(ctx, doupgit.CloneOptions{
		URL:         "https://github.com/owner/repo.git",
		Destination: "repo",
		Depth:       1,
		Auth:        doupgit.HTTPSAuth{User: "x-access-token", Pass: token},
	})
	if err != nil {
		return err
	}

	// Every branch's tip in one request, like `git ls-remote --symref origin HEAD 'refs/heads/*'`.
	heads, err := repo.RemoteHeads(ctx)
	if err != nil {
		return err
	}

	// The authors of its own commits & whether it's behind, fetched into a throwaway repo.
	status, err := repo.BranchStatusIsolated(ctx, "doup/foo", heads)
	if err != nil {
		return err
	}
	if status.Behind {
		log.Printf("doup/foo is behind %s", heads.DefaultBranch)
	}

	// Like `git worktree add -B doup/foo <tmp> HEAD`, leased at the tip that was vetted ("" = must not exist).
	worktree, err := repo.WorktreeAddAt(ctx, "doup/foo", heads.BranchTips["doup/foo"])
	if err != nil {
		return err
	}
	defer func() { _ = worktree.Remove(context.WithoutCancel(ctx)) }() // like `git worktree remove --force`
	if err := os.WriteFile(filepath.Join(worktree.Path(), "go.sum"), sum, 0o644); err != nil {
		return err
	}
	if _, err := worktree.Commit(ctx, "chore(doup): update foo"); err != nil { // `git add --all && git commit`
		return err
	}
	if err := worktree.PushForce(ctx); err != nil { // a `--force-with-lease` push
		return err
	}

	// Like `git push --force-with-lease origin :doup/old`, leased at the listed tip.
	return repo.DeleteRemoteBranchAt(ctx, "doup/old", heads.BranchTips["doup/old"])
}
```

This snippet is compiled as an example in [tests/example_test.go](./tests/example_test.go). `BranchStatus`,
`WorktreeAdd` & `DeleteRemoteBranch` are the same as their counterparts above, but ask `origin` for the branch's tip
themselves.

Every operation is synchronous, takes a `context.Context` (cancelling it kills git) & fails with a typed error, see
[Errors](#errors). Run operations concurrently with goroutines, see [Concurrency](#concurrency).

`DiscoverLocal(ctx, dir)` finds a repo that's already checked out instead, like `git -C <dir> rev-parse
--show-toplevel`, returning a `LocalRepo` with its working tree's `Root` & the URL of its `Origin`. It changes nothing.
It works from a subdir or a linked worktree, fails with a `NotARepoError` outside a working tree (bare repos included)
and with a `NoOriginError` when there's no `origin` remote. A relative local-path origin (eg: `../origin.git`) is made
absolute against the root, so it can be cloned from anywhere.

`ListFiles(ctx, root)` lists the files of a checked out repo the way git sees them, like `git ls-files --cached --others
--exclude-standard`: tracked files, & untracked files that no `.gitignore`, `.git/info/exclude` or global excludes file
ignores. Only regular files that exist are listed, so a tracked file deleted from the working tree, a symlink or a
submodule isn't, & nothing under `.git` is. Paths are relative to `root`, use `/`, are sorted & listed once (even with
merge conflicts). It changes nothing, & fails with a `NotARepoError` outside a working tree.

`Clone` checks its options before running git: the URL must be one git accepts, `Depth` must not be negative (0 clones
every commit), `Auth` must suit the URL's transport & `Destination` must not exist or be an empty dir. A relative
`Destination` is made absolute, so the clone keeps working if the process changes dir.

`ClonedRepo` keeps the clone's `Auth` in memory (never on disk), so later operations reach `origin` with the same
credentials. `Auth`, `ClonedRepo`, `Worktree` & `LocalRepo` redact secrets for every `fmt` verb & `slog`, & every error
message redacts URLs with `RedactURL`.

### Remote URLs

`SameRepo(a, b)` & `ParseRemoteLocation(url)` compare & take apart remote URLs whatever the transport:
`git@github.com:a/b.git`, `ssh://git@github.com/a/b` & `https://github.com/a/b.git` are all `github.com` & `a/b`. The
host is compared ignoring case, while the user, port & scheme don't matter. Any other URL (eg: a local path) has no
location, & is compared as written. A trailing `/` or `.git` never matters.

`RedactURL(url)` drops any password from a URL (`https://user:secret@host/a.git` is `https://user@host/a.git`), so it is
safe to show. A URL without one is returned unchanged.

### A branch's status

`RemoteHeads(ctx)` asks `origin` for its default branch (`DefaultBranch`), that branch's tip (`DefaultTip`) & the tip of
every branch (`BranchTips`) in one request, without changing the clone. It fails with a `NoDefaultBranchError` when
`origin`'s `HEAD` isn't a branch.

`BranchStatus(ctx, branch)` reports the commits a branch has on top of origin's default branch, & works whatever state
the clone is in (shallow, single-branch, branch created or force-pushed since cloning):

- It fetches only those commits, without file contents: `git fetch --filter=blob:none
  --shallow-exclude=refs/heads/<default> origin +refs/heads/<branch>:refs/remotes/origin/<branch>`. **This makes the
  clone a partial clone** (`remote.origin.promisor`), so later operations on it may fetch missing blobs lazily.
- `Authors` are the `%ae` of those commits, sorted & deduplicated, without applying a mailmap. They're read from the raw
  commit objects, as `git log` hides the parents of a commit on a shallow boundary.
- `Behind` is `false` when the branch's tip is the default branch's tip, or when one of its own commits has the default
  branch's tip as a parent (built on top of it, or merged it in). Otherwise it is `true`.
- A branch whose tip is the default branch's tip (including the default branch itself) has no authors & isn't behind,
  without fetching anything.
- A branch strictly behind the default branch (eg: merged) has no authors & is behind. git refuses a shallow-exclude
  fetch that would send nothing; over smart HTTP (eg: GitHub) that refusal is only `error processing shallow info`.
- **Merges stop the walk.** Shallow boundaries are per commit, so a merge of the default branch into the branch is a
  boundary & the commits behind it are not fetched: the merge's author is listed, the authors before it are not.
- A blank branch fails with `ErrEmptyBranch`, & one `origin` doesn't have with a `BranchNotFoundError`.

`BranchStatus` asks `origin` for the branch's tip first, & fetches into the clone. **To inspect many branches, prefer
`BranchStatusIsolated`**: list every tip once with `RemoteHeads` & pass it in. It fetches into a throwaway repository
(made with the clone's object format, URL & credentials, then deleted) instead of the clone, so the clone never becomes
a partial clone. As it never touches the clone, it may run alongside anything else, including other calls to it. It
doesn't leave a tracking ref behind to lease a later deletion, so pass the listed tip to `DeleteRemoteBranchAt`.

### Worktrees

`WorktreeAdd(ctx, branch)` checks `branch` out in a linked worktree in its own temp dir, so the clone's working tree is
never touched & each update starts clean. The branch is created, or reset if the clone already has it, at the clone's
`HEAD` (the default branch). It works from a shallow clone.

- `Commit(ctx, message)` stages every change (`git add --all`) & commits it, returning the new commit's id. It fails
  with `ErrNothingToCommit` when nothing changed, & `ErrEmptyCommitMessage` for a blank message.
- `PushForce(ctx)` pushes the branch to the same name on `origin` with `--force-with-lease`. The lease is `origin`'s tip
  of the branch when the worktree was added (or that it didn't exist then), then whatever this worktree last pushed. So
  a branch someone else pushed to or created in the meantime is never overwritten: that fails with a `StaleLeaseError`.
  A push `origin` refuses for another reason (eg: a protected branch) fails with a `PushRejectedError`.
- `WorktreeAddAt(ctx, branch, lease)` takes the lease instead of asking `origin`, eg: the tip the branch was vetted at,
  so a branch someone pushed to since it was vetted is never overwritten either. An empty lease means the branch must
  not exist.
- `Remove(ctx)` is `git worktree remove --force`, then deletes the temp dir. Go has no destructors, so **always** call
  it, eg: `defer worktree.Remove(context.WithoutCancel(ctx))`. It's idempotent, & should git fail it still deletes the
  worktree's admin dir (`.git/worktrees/<id>`) & the worktree, so the branch can be checked out again.

Commits are made as `DefaultIdentity()`, `doup[bot] <doup[bot]@users.noreply.github.com>` (`ClonedRepo.Identity()`), for
both author & committer, whatever the user's git config says, & are never signed. No hooks run at any step:
`core.hooksPath` points at an empty dir, so neither the user's (eg: a global hooks path) nor the clone's run.

### Deleting branches

`DeleteRemoteBranch(ctx, branch)` deletes `branch` on `origin` with a lease, so a branch someone pushed to since doup
last looked at it is never deleted:

- **The fetched lease**: the tip last fetched into `refs/remotes/origin/<branch>`, eg: by `BranchStatus` when vetting
  the branch. A branch that was never fetched is leased at the tip `origin` has just before deleting it.
- A branch that moved since fails with a `StaleLeaseError` & is left alone.
- A branch that doesn't exist on `origin`, or that someone else deletes meanwhile, is not an error.
- **`origin`'s default branch is never deleted**: that fails with a `DeleteDefaultBranchError`, without pushing.
- The clone's `refs/remotes/origin/<branch>` is deleted too, if it has one, as push only prunes it when the fetch
  refspec covers it, which a `--depth` (so single-branch) clone's does not. Without one, the clone is not written to.
- `pre-push` hooks never run.

`DeleteRemoteBranchAt(ctx, branch, lease)` takes **the given lease** instead, eg: the tip `RemoteHeads` listed, so it
only reaches `origin` to push the deletion. It doesn't look up `origin`'s default branch to refuse it (most remotes
refuse to delete it themselves), but is otherwise the same.

Branch names are checked with git's own rules (`git check-ref-format`, plus what `git branch` refuses: a leading `-` &
`HEAD`) before anything else, failing with `ErrEmptyBranch` or an `InvalidBranchError`.

### Update branch names

`UpdateBranch{Plugin, Dependency, Registry, Latest}.String()` names the branch a dependency update is pushed to, always
a valid branch name of the form `doup/<plugin>/<next|latest>/<dependency>-<hash>`. Every one starts with `BranchPrefix`
(`doup/`), which marks a branch as doup's own.

- `Plugin` is doup_config's `DoupRepoPlugin.Name()`. Plugin names are unique within a repo config (repeated plugins must
  each have an `id`), so the plugin's version & config don't need to be part of the name: no config hash is needed, &
  editing a plugin's `with` never renames its branches.
- `<hash>` is a short SHA-256 of the dependency's identity: `Plugin`, `Dependency` & `Registry` (an empty `Registry` is
  the same as none). It alone keeps distinct dependencies on distinct branches, & the same dependency on the same branch
  across runs.
- `<plugin>` & `<dependency>` are just for humans, sanitised with git's own rules (a port of gix-validate's
  `name_partial_or_sanitize`), with `/` replaced by `-` & truncated to 100 bytes, so every branch sits at the same depth
  & one can never be the "directory" of another, which git refuses.

```go
doupgit.UpdateBranch{Plugin: plugin.Name(), Dependency: "serde"}.String() // "doup/cargo/next/serde-<hash>"
```

`GroupBranch{Group, Latest}.String()` names the branch of a group's updates of one kind (see doup_core's dependency
rules), `doup/group/<next|latest>/<group>-<hash>`, exactly as deep as an update branch. Its `<hash>` is a short SHA-256
of a NUL, `group`, a NUL & the group's whole name: an `UpdateBranch`'s hash input starts with a plugin name, never empty
nor starting with a NUL, so the two can never be hashed from the same input, even for a plugin named `group`. The
`<group>` segment is sanitised & cut to 100 bytes like the others.

```go
doupgit.GroupBranch{Group: "golang-x"}.String() // "doup/group/next/golang-x-<hash>"
```

### Concurrency

Every type is safe for concurrent use, but git itself locks a repository's refs & index while it writes them:

- **May run concurrently** on the same clone: `PushForce` & `DeleteRemoteBranchAt` for different branches, &
  `BranchStatusIsolated` alongside anything at all. These are tested too.
- **Serialise per clone**: everything else writes to the clone, eg: `BranchStatus` fetches into it, `WorktreeAdd`
  registers a worktree & `DeleteRemoteBranch` may delete a tracking ref.

Operations on different clones never interfere.

## Authentication

`Auth` is `HTTPSAuth` or `SSHAuth` (or a pointer to one), mirroring doup_config's `DoupBotRepoAuth` without importing
it, & must suit the URL's transport or `Clone` fails with an `AuthMismatchError`. Without `Auth`, the user's existing
git & ssh setup is used. How credentials reach git is recorded in
[ADR-0020](../../docs/decisions/0020-keep-git-credentials-off-disk-and-out-of-arguments.md).

- `HTTPSAuth{User, Pass}`: a basic auth `http.<origin>.extraheader` is passed through `GIT_CONFIG_*` env vars, never in
  args (which `ps` shows), & only for the remote's own origin (its scheme, host & port).
- `SSHAuth{Key}`: the key (an unencrypted OpenSSH private key, Ed25519, ECDSA or RSA) is held by an ssh-agent served
  from doup's own process (`golang.org/x/crypto/ssh/agent`), so it never touches disk. Only the public key & the agent's
  socket live in an owner-only temp dir, deleted after each git command, so a SIGKILL leaves nothing secret behind. git
  runs `ssh -o IdentityAgent=SSH_AUTH_SOCK -o IdentitiesOnly=yes -o ControlPath=none -i <key>.pub -o BatchMode=yes -o
  StrictHostKeyChecking=accept-new` with `SSH_AUTH_SOCK` pointing at the agent, so only this key is ever offered, & a
  multiplexed connection from the user's ssh config is neither reused nor left running. An unknown host key is trusted
  on first use & recorded in the user's `known_hosts`, & a changed one fails.
  - The agent only lists & signs with its key, refusing everything else, including SHA-1 (`ssh-rsa`) RSA signatures
    (`rsa-sha2-256` / `rsa-sha2-512` only).
  - On Windows the agent is a randomly named pipe only the current user may open (via `Microsoft/go-winio`), & the
    command runs Windows' own OpenSSH, because the MSYS ssh bundled with Git for Windows can't reach named pipes. The
    pipe is named in a small `ssh_config` beside the public key & passed with `-F`, as the MSYS shell that runs
    `GIT_SSH_COMMAND` mangles a `\\.\pipe\...` path given via the environment or arguments.

git never prompts: `GIT_TERMINAL_PROMPT=0` stops terminal prompts, a set but empty `GIT_ASKPASS` stops git running an
askpass program (eg: the one VS Code sets, or `core.askPass`/`SSH_ASKPASS`), & `SSH_ASKPASS_REQUIRE=never` stops ssh
running one. Missing or wrong credentials fail with an `AuthenticationFailedError` instead.

## Errors

Errors are idiomatic Go, matched with `errors.Is` (sentinels) & `errors.As` (types). git exits 128 for nearly
everything, so failures are classified by reading its stderr, which `LC_ALL=C` keeps in English; anything unrecognised
is a `*CommandError{Args, ExitCode, Stderr}`, its `Args` with URLs redacted. A context cancellation wraps `ctx.Err()`.
No error message ever contains a password, token or key.

| Error                                                                               | When                                                         |
| ----------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| `ErrGitNotInstalled`                                                                | No `git` on `PATH`.                                          |
| `ErrEmptyBranch`, `*InvalidBranchError`                                             | A branch name git refuses.                                   |
| `ErrEmptyCommitMessage`, `ErrNothingToCommit`                                       | `Worktree.Commit` with nothing to say, or nothing to commit. |
| `*InvalidURLError`, `*AuthMismatchError`, `*DestinationNotEmptyError`               | Bad `CloneOptions`, checked before running git.              |
| `ErrEncryptedSSHKey`, `*InvalidSSHKeyError`, `*SSHNotFoundError`                    | An `SSHAuth` that can't be used.                             |
| `*AuthenticationFailedError`, `*RepositoryNotFoundError`, `*RemoteUnreachableError` | Reaching `origin` failed.                                    |
| `*BranchNotFoundError`, `*NoDefaultBranchError`                                     | `origin` has no such branch, or its `HEAD` isn't a branch.   |
| `*StaleLeaseError`, `*PushRejectedError`, `*DeleteDefaultBranchError`               | A push or delete that was refused.                           |
| `*NotARepoError`, `*NoOriginError`                                                  | `DiscoverLocal` or `ListFiles` found no usable repo.         |
| `*InvalidCommitError`                                                               | A commit object that couldn't be parsed.                     |
| `*CommandError`                                                                     | Anything else git failed at.                                 |

## Tracing & logging

As [ADR-0031](../../docs/decisions/0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md) asks,
every public operation starts a span named `git.<operation>` (eg: `git.clone`, `git.push_force`) from OpenTelemetry's
global tracer provider, with the redacted URL (`git.url`), branch (`git.branch`) or depth (`git.depth`) as attributes
where they apply. A failed operation records its error & sets the span's status to error. This module never installs a
provider, so spans are no-ops until the caller (eg: doup's CLI) installs one.

Every git process is logged with `slog.DebugContext` on the default logger, as `ran git` with its `args` (URLs
redacted), `dir`, `exit_code` & `duration`. Its environment, which holds the credentials, is never logged.

## Adding an operation

Only add operations doup actually needs:

1. Build its git invocation in [src/invocations.go](./src/invocations.go): secrets only ever go in `env` (see
   `authEnv`), never `args`, & anything reaching `origin` goes through `ClonedRepo.runRemote`, which starts & stops the
   ssh agent.
2. Map its failures to typed errors in [src/classify.go](./src/classify.go), redacting URLs.
3. Add the method in `src/`, validating input up front (eg: `validateBranch`) & wrapping it in a span with `startSpan`,
   & re-export anything new in [lib.go](./lib.go).
4. Unit test the invocation, parsing & classification in `src/` (no git, no disk), & the behaviour end to end against
   the `file://` fixture in [tests/](./tests/).

## Testing

```sh
task test:unit        # src/, no git & no disk
task test:integration # tests/, runs git against file:// & local smart HTTP remotes (cacheable, no network)
task test:e2e         # tests/e2e/, clones from GitHub over HTTPS & SSH (always re-run)
```

The integration tests isolate git from your own config (`GIT_CONFIG_GLOBAL`, `GIT_CONFIG_NOSYSTEM`) & need
`git-http-backend` (shipped with git) & `ssh`. The e2e test that clones from GitHub over HTTPS needs the network.

The SSH e2e test against GitHub needs a repo & a read-only deploy key for it. It is skipped unless both are set (eg: in
the gitignored `.env` at the repo's root, which `task` loads), & fails in CI (`CI` set) if they are missing:

```sh
DOUP_TEST_SSH_URL=git@github.com:owner/repo.git
DOUP_TEST_SSH_KEY="-----BEGIN OPENSSH PRIVATE KEY-----
...
-----END OPENSSH PRIVATE KEY-----"
```
