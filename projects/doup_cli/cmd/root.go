package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"charm.land/fang/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/spf13/cobra"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupselfupdate "github.com/brad-jones/doup-openspec/projects/doup_selfupdate"
)

// app is one execution of doup: its streams, its global flags & what they set up.
type app struct {
	stdout io.Writer
	// stderr is shared by log records & progress, so neither ever splits a line of the other.
	stderr                 *stderrWriter
	outProfile, errProfile colorprofile.Profile
	getenv                 func(string) string

	verbose, quiet int
	logFormat      string
	// progressMode is --progress, & liveProgress whether it resolved to drawing progress live, see ADR-0043.
	progressMode string
	liveProgress bool
	// errTerminal is whether stderr is a terminal, swapped for a fake in tests.
	errTerminal func() bool

	level   slog.Level
	secrets *secrets
	// console is the handler writing records to stderr, which plain progress writes its records through too.
	console      slog.Handler
	logger       *slog.Logger
	telemetry    *telemetry
	span         trace.Span
	flushTimeout time.Duration

	// runUpdate, runLocal, runRebase, runLock, runAdd, runRemove, runCacheRead & runCacheClear run the pipeline (over
	// the bot's repos, the local repo or one pull request), locking, adding, removing & reading & clearing the caches,
	// swapped for fakes in tests.
	runUpdate     func(context.Context, doupcore.Options) *doupcore.UpdateReport
	runLocal      func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error)
	runRebase     func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error)
	runLock       func(context.Context, doupcore.LockOptions) (*doupcore.LockReport, error)
	runAdd        func(context.Context, doupcore.AddOptions) (*doupcore.AddReport, error)
	runRemove     func(context.Context, doupcore.RemoveOptions) (*doupcore.RemoveReport, error)
	runCacheRead  func(context.Context, doupcore.CacheOptions) ([]doupcore.CacheStatus, error)
	runCacheClear func(context.Context, doupcore.CacheOptions) ([]string, error)

	// args are the arguments execute was given, which self-update hands over to the new doup.
	args []string
	// stdin is where answers to questions are read from, a line at a time by lines, & terminal is whether stdin &
	// stderr are both terminals, so questions can be asked.
	stdin     io.Reader
	terminal  func() bool
	linesOnce sync.Once
	lines     <-chan line
	// newSelfUpdater, executable, probe, handOver & planUpgrade find, verify & install doup's latest release, check the
	// new doup accepts the hand over & hand over to it, & plan upgrading the plugins, swapped for fakes in tests.
	newSelfUpdater func(doupselfupdate.Options) selfUpdater
	executable     func() (string, error)
	probe          func(ctx context.Context, exe string, args []string) error
	handOver       func(exe string, args []string) error
	planUpgrade    func(context.Context, doupcore.UpgradeOptions) (upgradePlan, error)

	// newPrompter, runDiscoverInit, runInit, latestRelease, machineTimeZone & ghAuthToken ask init's questions,
	// discover & set up the repo, find doup's latest release, the machine's time zone & the GitHub CLI's token,
	// swapped for fakes in tests.
	newPrompter     func() prompter
	runDiscoverInit func(context.Context, string) (*doupcore.InitDiscovery, error)
	runInit         func(context.Context, doupcore.InitOptions) (*doupcore.InitReport, error)
	latestRelease   func(context.Context) (string, error)
	machineTimeZone func() string
	ghAuthToken     func(ctx context.Context, host string) string
}

// newApp is doup writing to stdout & stderr, with environ (`KEY=value` pairs) in place of the process env.
func newApp(stdout, stderr io.Writer, environ []string) *app {
	a := &app{
		stdout:        stdout,
		stderr:        &stderrWriter{w: stderr},
		outProfile:    detectProfile(stdout, environ),
		errProfile:    detectProfile(stderr, environ),
		getenv:        lookupEnv(environ),
		level:         slog.LevelWarn,
		secrets:       &secrets{},
		logger:        slog.New(slog.DiscardHandler),
		flushTimeout:  5 * time.Second,
		runUpdate:     doupcore.Update,
		runLocal:      doupcore.UpdateLocal,
		runRebase:     doupcore.Rebase,
		runLock:       doupcore.Lock,
		runAdd:        doupcore.Add,
		runRemove:     doupcore.Remove,
		runCacheRead:  doupcore.ReadCaches,
		runCacheClear: doupcore.ClearCaches,

		stdin:          os.Stdin,
		terminal:       stdinAndStderrAreTerminals,
		errTerminal:    func() bool { return isTerminal(stderr) },
		newSelfUpdater: newSelfUpdater,
		executable:     doupselfupdate.Executable,
		probe:          probe,
		handOver:       handOver,
		planUpgrade:    planUpgrade,

		runDiscoverInit: doupcore.DiscoverInit,
		runInit:         doupcore.Init,
		ghAuthToken:     ghAuthToken,
	}
	// Questions are drawn on the terminal itself, not through the lock log records & progress lines share.
	a.newPrompter = func() prompter { return newHuhPrompter(a.stdin, stderr, a.errProfile) }
	a.latestRelease = a.latestDoupRelease
	a.machineTimeZone = func() string { return localTimeZone(a.getenv, os.Readlink) }
	return a
}

// extraCommands are the subcommands builds with other tags add, eg: preview-progress. None in a release build.
var extraCommands []func(*app) *cobra.Command

func (a *app) command() *cobra.Command {
	root := &cobra.Command{
		Use:   "doup",
		Short: "Keeps the dependencies of repos up to date through pull requests.",
		Long: "doup keeps the dependencies of repos up to date through pull requests, with plugins for each\n" +
			"platform & ecosystem, run as containers that never see a real secret.",
		PersistentPreRunE: a.setup,
	}
	flags := root.PersistentFlags()
	flags.CountVarP(&a.verbose, "verbose", "v", "log more: -v info, -vv debug, -vvv trace (default: warnings & errors)")
	flags.CountVarP(&a.quiet, "quiet", "q", "log less: -q errors only & no progress, -qq nothing")
	flags.StringVar(&a.logFormat, "log-format", "human", "the format of logs on stderr: human or json")
	flags.StringVar(&a.progressMode, "progress", "auto",
		"how progress is shown on stderr: tty draws it live, plain writes a record per event like the logs, "+
			"auto is tty on a terminal with human logs, else plain")
	root.AddCommand(a.initCommand(), a.updateCommand(), a.rebaseCommand(), a.lockCommand(), a.addCommand(),
		a.removeCommand(), a.cacheCommand(), a.selfUpdateCommand())
	for _, extra := range extraCommands {
		root.AddCommand(extra(a))
	}
	return root
}

// execute runs doup with args & returns its exit status: an exitError's code, else 1 for any other error.
func (a *app) execute(ctx context.Context, args []string) int {
	a.args = args
	root := a.command()
	root.SetArgs(args)
	root.SetOut(a.stdout)
	root.SetErr(a.stderr)
	err := fang.Execute(ctx, root, fang.WithVersion(version), fang.WithErrorHandler(a.handleError))
	a.teardown(err)
	if exit := (*exitError)(nil); errors.As(err, &exit) {
		return exit.code
	}
	if err != nil {
		return 1
	}
	return 0
}

// setup reads the global flags & env, then starts logging, telemetry & the command's root span.
func (a *app) setup(cmd *cobra.Command, _ []string) error {
	level, err := a.pickLevel()
	if err != nil {
		return err
	}
	if a.liveProgress, err = a.pickLiveProgress(); err != nil {
		return err
	}
	console, err := a.consoleHandler()
	if err != nil {
		return err
	}
	config, err := detectTelemetry(a.getenv)
	if err != nil {
		return err
	}
	a.level, a.console = level, console

	handlers := []slog.Handler{console}
	if config.on() {
		if a.telemetry, err = startTelemetry(cmd.Context(), config, version); err != nil {
			return fmt.Errorf("failed to start exporting telemetry: %w", err)
		}
		handlers = append(handlers, a.telemetry.logHandler())
	}
	a.logger = slog.New(newRedactHandler(a.secrets, level, slog.NewMultiHandler(handlers...)))
	// Export failures are only ever logged to the console, so a failing exporter can't feed itself.
	exportLogger := slog.New(newRedactHandler(a.secrets, level, console))
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		exportLogger.Warn("failed to export telemetry", "error", err)
	}))
	otel.SetTextMapPropagator(propagation.TraceContext{})

	ctx, span := otel.Tracer("github.com/brad-jones/doup-openspec/projects/doup_cli").Start(cmd.Context(),
		cmd.CommandPath())
	a.span = span
	cmd.SetContext(ctx)
	return nil
}

// teardown ends the root span with the command's error, & flushes telemetry, waiting no longer than flushTimeout.
func (a *app) teardown(err error) {
	if a.span != nil {
		if err != nil {
			masked := a.secrets.mask(err.Error())
			a.span.RecordError(errors.New(masked))
			a.span.SetStatus(codes.Error, masked)
		}
		a.span.End()
	}
	if a.telemetry != nil {
		ctx, cancel := context.WithTimeout(context.Background(), a.flushTimeout)
		defer cancel()
		a.telemetry.shutdown(ctx)
	}
}

// handleError shows the error a command failed with, masking every secret doup knows of. An exitError isn't shown, as
// the doup handed over to already showed its own.
func (a *app) handleError(_ io.Writer, styles fang.Styles, err error) {
	if exit := (*exitError)(nil); errors.As(err, &exit) {
		return
	}
	err = errors.New(a.secrets.mask(err.Error()))
	if a.errProfile == colorprofile.NoTTY {
		_, _ = fmt.Fprintln(a.stderr, err.Error())
		return
	}
	fang.DefaultErrorHandler(&colorprofile.Writer{Forward: a.stderr, Profile: a.errProfile}, styles, err)
}
