package src

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"time"
)

// baseEnv is set on every git invocation: never prompt for credentials (doup runs unattended), & untranslated
// messages, as failures are classified by reading stderr.
//
// GIT_TERMINAL_PROMPT only stops git prompting on the terminal; it still runs an askpass program (eg: the one VS Code
// sets in GIT_ASKPASS). A set but empty GIT_ASKPASS is no askpass at all, without falling back to `core.askPass` or
// SSH_ASKPASS, & SSH_ASKPASS_REQUIRE=never stops ssh running one too.
var baseEnv = []string{"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS_REQUIRE=never", "LC_ALL=C"}

// waitDelay bounds how long a cancelled git is waited on, eg: when an ssh it spawned still holds its pipes.
const waitDelay = 5 * time.Second

// invocation is one run of git.
type invocation struct {
	args []string
	// env is set on top of the current process's environment & baseEnv, later entries winning.
	env []string
	// dir is where git runs, the current dir when empty.
	dir string
	// stdin is fed to git, which gets no stdin when nil.
	stdin []byte
}

// classifier reads a failed git's stderr, returning the error it describes or nil when it does not recognise it.
type classifier func(stderr string) error

// run runs git and returns its stdout, turning a failure into the error classify reads from stderr, or a
// CommandError. Cancelling ctx kills git. Each run is logged at debug level, see logInvocation.
func run(ctx context.Context, inv invocation, classify classifier) ([]byte, error) {
	cmd := gitCommand(ctx, inv)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	start := time.Now()
	err := cmd.Run()
	args := redactArgs(inv.args)
	logInvocation(ctx, slog.Default(), args, inv.dir, cmd.ProcessState, time.Since(start))
	if err == nil {
		return stdout.Bytes(), nil
	}
	if errors.Is(err, exec.ErrNotFound) {
		return nil, ErrGitNotInstalled
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("git %s: %w", subcommand(inv.args), ctxErr)
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return nil, fmt.Errorf("run git %s: %w", subcommand(inv.args), err)
	}
	if classify != nil {
		if classified := classify(stderr.String()); classified != nil {
			return nil, classified
		}
	}
	return nil, &CommandError{Args: args, ExitCode: exitErr.ExitCode(), Stderr: string(bytes.TrimSpace(stderr.Bytes()))}
}

// gitCommand is the git process for inv, its env being the current process's, then baseEnv, then inv's own, so the
// later entries win.
func gitCommand(ctx context.Context, inv invocation) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", inv.args...)
	cmd.Dir = inv.dir
	cmd.Env = append(append(os.Environ(), baseEnv...), inv.env...)
	cmd.WaitDelay = waitDelay
	if inv.stdin != nil {
		cmd.Stdin = bytes.NewReader(inv.stdin)
	}
	return cmd
}

// redactArgs is args with any URL among them redacted.
func redactArgs(args []string) []string {
	redacted := make([]string, len(args))
	for i, arg := range args {
		redacted[i] = RedactURL(arg)
	}
	return redacted
}

// logInvocation logs one run of git at debug level: its (redacted) args, dir, exit code & duration. Its env is never
// logged, as it holds the credentials. The exit code is -1 when git never started, or was killed.
func logInvocation(
	ctx context.Context, logger *slog.Logger, args []string, dir string, state *os.ProcessState, duration time.Duration,
) {
	exitCode := -1
	if state != nil {
		exitCode = state.ExitCode()
	}
	logger.DebugContext(ctx, "ran git",
		slog.Any("args", args), slog.String("dir", dir), slog.Int("exit_code", exitCode),
		slog.Duration("duration", duration),
	)
}

// exitedWith reports whether err is git exiting with code, which some commands use to answer a question rather than
// to fail, eg: `git diff --quiet`.
func exitedWith(err error, code int) bool {
	var commandErr *CommandError
	return errors.As(err, &commandErr) && commandErr.ExitCode == code
}
