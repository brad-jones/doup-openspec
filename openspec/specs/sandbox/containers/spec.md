# sandbox/containers Specification

## Purpose

Defines how a container is described & checked, how a long running process is started with its stdio attached, how a
container is run to completion, & how every container is removed once it is done.

## Requirements

### Requirement: A container is described by intent

A container SHALL be described by its image (required), & optionally its entrypoint, its command (an argv, with no
implicit shell), env (`KEY=value`), working dir, user (`uid[:gid]` or a name the image knows), host mounts, files,
granted capabilities & whether its root filesystem is read-only. Anything left empty SHALL take the image's default.

#### Scenario: Image defaults

- **WHEN** a container is described with only an image
- **THEN** it runs the image's entrypoint & command, as the image's user, in the image's working dir

#### Scenario: No implicit shell

- **WHEN** a container's command is `["echo", "$HOME"]`
- **THEN** it prints `$HOME` literally

### Requirement: Descriptions are checked before anything is created

A description SHALL be rejected with an invalid description error giving the reason, before anything is pulled or
created, when: it has no image; an env entry isn't `KEY=value` with a non-empty key; a mount's source or target, a
file's path or the working dir isn't absolute; or it has files while its root filesystem is read-only.

#### Scenario: Relative mount

- **WHEN** a container is described with a mount whose source is `./workspace`
- **THEN** the call fails with an invalid description error naming `./workspace`

#### Scenario: Bad env entry

- **WHEN** a container is described with env `FOO`
- **THEN** the call fails with an invalid description error naming `FOO`

#### Scenario: Files on a read-only root

- **WHEN** a container with a read-only root filesystem is described with a file
- **THEN** the call fails with an invalid description error

### Requirement: The last value of a repeated env key wins

When an env key is repeated, the container SHALL see only the last value given for it, so appending to a caller's env
forces a value.

#### Scenario: Repeated key

- **WHEN** a container is described with env `A=1` then `A=2`
- **THEN** the container sees `A=2`

### Requirement: Mounts bind host paths

Each mount SHALL bind an existing host path into the container at its target, read-only when asked. A read-only mount
SHALL NOT be writable from inside the container.

#### Scenario: Read-only mount

- **GIVEN** a container with a host dir mounted read-only at `/init`
- **WHEN** the container writes to `/init/x`
- **THEN** the write fails, & the host dir is unchanged

### Requirement: Files are written into a container before it starts

Each file SHALL be written at its absolute path in the container, with its content & mode (`0644` by default), before
the container's process starts, creating missing parent directories. Files SHALL NOT be written to the host's
filesystem.

#### Scenario: CA certificate

- **WHEN** a container is described with the file `/etc/doup/ca.pem` holding a PEM certificate
- **THEN** the container's process can read that certificate from `/etc/doup/ca.pem` when it starts

#### Scenario: Executable file

- **WHEN** a container is described with the file `/bin/probe` with mode `0755` & is run with command `["/bin/probe"]`
- **THEN** the file is executed

### Requirement: Running a container to completion

Running a container SHALL block until it exits & return its exit code, its stdout & its stderr, collected separately.
Its stdin SHALL be empty. A non-zero exit SHALL fail with an exit error that holds the same result.

#### Scenario: Success

- **WHEN** a container runs `sh -c "echo out; echo err >&2"` to completion
- **THEN** the result has exit code 0, stdout `out\n` & stderr `err\n`

#### Scenario: Non-zero exit

- **WHEN** a container runs `sh -c "echo oops >&2; exit 3"` to completion
- **THEN** the call fails with an exit error holding exit code 3 & stderr `oops\n`

### Requirement: Output is reported line by line as it is written

When a container is given an output callback, it SHALL be called with each line the container writes, & which stream it
was on, as it is written. For a run to completion, output SHALL be collected whether or not a callback is given. The
callback SHALL be called from one goroutine per container.

#### Scenario: Streaming output

- **GIVEN** a container that prints `a`, sleeps, then prints `b`
- **WHEN** it is run with an output callback
- **THEN** the callback gets `a` on stdout before the container prints `b`

### Requirement: Starting a long running process

Starting a container SHALL return once it is running, with its stdin & stdout attached as streams. Its stderr SHALL go,
line by line, to its output callback. No output SHALL be missed, even when it is written as soon as the process starts.
The process's exit SHALL be observable, with its exit code.

#### Scenario: Speaking over stdio

- **GIVEN** a started container running `cat`
- **WHEN** the caller writes `hello\n` to its stdin
- **THEN** the caller reads `hello\n` from its stdout

#### Scenario: Exit is observable

- **GIVEN** a started container
- **WHEN** its process exits with code 2
- **THEN** waiting on it returns exit code 2

### Requirement: Stopping a process

Stopping a started container SHALL close its stdin, give it a grace period of 5 seconds to exit, kill it if it hasn't, &
remove it. Closing its stdin alone SHALL close only its stdin.

#### Scenario: Exits on end of input

- **GIVEN** a started container that exits when its stdin closes
- **WHEN** it is stopped
- **THEN** it exits on its own within the grace period & is removed

#### Scenario: Ignores end of input

- **GIVEN** a started container that ignores its stdin closing
- **WHEN** it is stopped
- **THEN** it is killed once the grace period ends & is removed

### Requirement: Every container is removed once it is done

Every container SHALL be removed once its process has exited, however it ended: success, failure, cancellation or the
caller's context being done. Removal SHALL still be attempted when the caller's context is already cancelled.

#### Scenario: Cancelled run

- **GIVEN** a container running `sleep 600` to completion
- **WHEN** the caller's context is cancelled
- **THEN** the container is killed & removed, & the call fails with the context's error

#### Scenario: Deadline

- **WHEN** a container is run to completion with a context whose deadline passes first
- **THEN** the call fails with the deadline exceeded error, & no container is left behind

### Requirement: A process reports when it has finished

A started process SHALL report when it has finished: it has exited, & every line of its output, a last line without a
newline included, has been delivered to its output callback & its stdout has ended.

#### Scenario: Last line delivered

- **GIVEN** a started container that writes `fatal` to its stderr, without a newline, & exits
- **WHEN** the caller waits for it to finish
- **THEN** its output callback has already received `fatal`, & its exit code is known
