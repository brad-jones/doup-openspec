package main

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"

	"charm.land/log/v2"
	"github.com/charmbracelet/colorprofile"
)

const (
	// levelTrace is below slog's debug, for -vvv.
	levelTrace = slog.Level(-8)
	// levelOff is above every record's level, for -qq.
	levelOff = slog.Level(1 << 20)
)

var levels = []struct {
	name  string
	level slog.Level
}{
	{"trace", levelTrace},
	{"debug", slog.LevelDebug},
	{"info", slog.LevelInfo},
	{"warn", slog.LevelWarn},
	{"error", slog.LevelError},
	{"off", levelOff},
}

// pickLevel is the log level asked for by DOUP_LOG, whatever the flags, else by -v & -q.
func (a *app) pickLevel() (slog.Level, error) {
	if value := a.getenv("DOUP_LOG"); value != "" {
		return parseLevel(value)
	}
	if a.verbose > 0 && a.quiet > 0 {
		return 0, fmt.Errorf("invalid argument: --verbose & --quiet can't be given together")
	}
	return levelFromFlags(a.verbose, a.quiet), nil
}

func levelFromFlags(verbose, quiet int) slog.Level {
	switch {
	case verbose >= 3:
		return levelTrace
	case verbose == 2:
		return slog.LevelDebug
	case verbose == 1:
		return slog.LevelInfo
	case quiet >= 2:
		return levelOff
	case quiet == 1:
		return slog.LevelError
	default:
		return slog.LevelWarn
	}
}

func parseLevel(value string) (slog.Level, error) {
	names := make([]string, len(levels))
	for i, l := range levels {
		if strings.EqualFold(strings.TrimSpace(value), l.name) {
			return l.level, nil
		}
		names[i] = l.name
	}
	return 0, fmt.Errorf("invalid argument %q for DOUP_LOG: must be one of %s", value, strings.Join(names, ", "))
}

// showProgress says whether progress lines are shown: only at warn or more verbose.
func (a *app) showProgress() bool { return a.level <= slog.LevelWarn }

// consoleHandler writes every record it is given to stderr, in the format of --log-format. Levels are filtered by the
// redacting handler that wraps it.
func (a *app) consoleHandler() (slog.Handler, error) {
	switch a.logFormat {
	case "human":
		logger := log.NewWithOptions(a.stderr, log.Options{Level: log.Level(levelTrace)})
		logger.SetColorProfile(a.errProfile)
		styles := log.DefaultStyles()
		styles.Levels[log.Level(levelTrace)] = styles.Levels[log.DebugLevel].SetString("TRAC")
		logger.SetStyles(styles)
		return logger, nil
	case "json":
		return slog.NewJSONHandler(a.stderr, &slog.HandlerOptions{
			Level: levelTrace,
			ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
				if len(groups) == 0 && attr.Key == slog.LevelKey && attr.Value.Any() == levelTrace {
					attr.Value = slog.StringValue("TRACE")
				}
				return attr
			},
		}), nil
	default:
		return nil, fmt.Errorf("invalid argument %q for \"--log-format\" flag: must be human or json", a.logFormat)
	}
}

// detectProfile is how w can be styled, judged from environ: not at all unless it is a terminal & NO_COLOR is unset.
func detectProfile(w io.Writer, environ []string) colorprofile.Profile {
	if lookupEnv(environ)("NO_COLOR") != "" {
		return colorprofile.NoTTY
	}
	return colorprofile.Detect(w, environ)
}

// lookupEnv reads environ (`KEY=value` pairs) as os.Getenv reads the process env, the last of a repeated key winning.
func lookupEnv(environ []string) func(string) string {
	env := make(map[string]string, len(environ))
	for _, pair := range environ {
		if key, value, ok := strings.Cut(pair, "="); ok {
			env[key] = value
		}
	}
	return func(key string) string { return env[key] }
}

// lockedWriter serialises writes, so lines written from different goroutines never interleave.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
