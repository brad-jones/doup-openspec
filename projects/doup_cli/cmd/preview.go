//go:build preview

package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func init() {
	extraCommands = append(extraCommands, (*app).previewCommand)
}

// scenarioNames are the names of the scenarios, in order.
func scenarioNames() []string {
	names := make([]string, len(scenarios))
	for i, s := range scenarios {
		names[i] = s.name
	}
	return names
}

func (a *app) previewCommand() *cobra.Command {
	var list bool
	var speed float64
	cmd := &cobra.Command{
		Use:    "preview-progress [scenario]",
		Short:  "Plays a scripted, mocked update through the real progress rendering.",
		Hidden: true,
		Long: "Plays a scripted scenario of the events a run reports, through the progress rendering `doup update` uses,\n" +
			"then writes a mocked report. It needs no Docker, network, config or token, & changes no file. Only built\n" +
			"with the `preview` build tag, see `task run:preview-progress`.",
		Example: "  doup preview-progress\n  doup preview-progress many-repos --speed 4\n  doup preview-progress --list",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if list {
				for _, s := range scenarios {
					_, _ = fmt.Fprintf(a.stdout, "%-14s %s\n", s.name, s.description)
				}
				return nil
			}
			name := scenarios[0].name
			if len(args) == 1 {
				name = args[0]
			}
			return a.preview(cmd.Context(), name, speed)
		},
	}
	cmd.Flags().BoolVar(&list, "list", false, "list the scenarios & what each shows")
	cmd.Flags().Float64Var(&speed, "speed", 1, "how much faster to play it: 2 is twice as fast, 0 plays it instantly")
	return cmd
}

// preview plays the scenario called name through the observer `doup update` installs, at speed times real time.
func (a *app) preview(ctx context.Context, name string, speed float64) error {
	if speed < 0 {
		return fmt.Errorf("invalid --speed %g: it can't be negative", speed)
	}
	var chosen *scenario
	for i := range scenarios {
		if scenarios[i].name == name {
			chosen = &scenarios[i]
		}
	}
	if chosen == nil {
		return fmt.Errorf("unknown scenario %q: the scenarios are %s", name, strings.Join(scenarioNames(), ", "))
	}
	steps, report := chosen.build()
	// The renderer gets its own context, so a scripted interrupt shows the run stopping while the playback goes on.
	renderCtx, interrupt := context.WithCancel(ctx)
	defer interrupt()
	progress := a.newProgress(renderCtx, false)
	observe := progress.observer()
	var previous time.Duration
	for _, s := range steps {
		if speed > 0 {
			timer := time.NewTimer(time.Duration(float64(s.at-previous) / speed))
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				progress.close()
				return ctx.Err()
			}
		}
		previous = s.at
		if chosen.interruptAt > 0 && s.at >= chosen.interruptAt {
			interrupt()
		}
		if observe != nil {
			observe(s.event)
		}
	}
	progress.close()
	writeReport(a.stdout, a.outProfile, a.secrets, report)
	return nil
}
