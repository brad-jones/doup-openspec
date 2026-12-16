package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

func (a *app) cacheCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cache",
		Short: "Shows & clears doup's caches.",
		Long: "Shows & clears the caches doup keeps between runs, in doup's cache dir: DOUP_CACHE_DIR when it is set\n" +
			"(a relative path is read from the current dir), else the doup dir in the OS's per-user cache dir,\n" +
			"eg: ~/.cache/doup. doup update uses the same dir.\n\n" +
			"The proxy cache, in the proxy dir, holds the responses the proxy cached for plugins. Neither command\n" +
			"needs a container runtime or a config, & both are safe while doup update runs.\n\n" +
			"Plugin & tool images aren't doup's caches: they are kept by the container runtime & removed with it,\n" +
			"eg: docker image prune.",
		Example: "  doup cache info\n  doup cache clear\n  doup cache clear proxy\n" +
			"  DOUP_CACHE_DIR=/tmp/doup doup cache info",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(a.cacheInfoCommand(), a.cacheClearCommand())
	return cmd
}

func (a *app) cacheInfoCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "info",
		Short: "Shows each cache: how many responses it holds, their size & its dir.",
		Long: "Writes one line per cache: its name, how many responses it holds, their total size & its dir. A cache\n" +
			"whose dir doesn't exist yet holds nothing. Nothing is created, changed or removed.",
		Example: "  doup cache info",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := doupcore.CacheDir(a.getenv)
			if err != nil {
				return err
			}
			statuses, err := a.runCacheRead(cmd.Context(), doupcore.CacheOptions{Dir: dir, Logger: a.logger})
			if err != nil {
				return err
			}
			a.writeCacheInfo(statuses)
			return nil
		},
	}
}

func (a *app) cacheClearCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "clear [CACHE...]",
		Short: "Empties each CACHE, or every cache.",
		Long: "Empties each CACHE, or every cache when none is given, & says which were cleared. The only cache is\n" +
			"proxy. A cache whose dir doesn't exist is already empty, & nothing is created.",
		Example:   "  doup cache clear\n  doup cache clear proxy",
		ValidArgs: doupcore.CacheNames(),
		Args: func(_ *cobra.Command, args []string) error {
			names := doupcore.CacheNames()
			for _, arg := range args {
				if !slices.Contains(names, arg) {
					return fmt.Errorf("invalid argument: %w", &doupcore.UnknownCacheError{Name: arg})
				}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := doupcore.CacheDir(a.getenv)
			if err != nil {
				return err
			}
			cleared, err := a.runCacheClear(cmd.Context(),
				doupcore.CacheOptions{Dir: dir, Caches: args, Logger: a.logger})
			if err != nil {
				return err
			}
			var b strings.Builder
			for _, name := range cleared {
				fmt.Fprintf(&b, "cleared the %s cache\n", name)
			}
			writeMasked(a.stdout, a.outProfile, a.secrets, b.String())
			return nil
		},
	}
}

// writeCacheInfo writes a line per cache: its name, responses, size & dir.
func (a *app) writeCacheInfo(statuses []doupcore.CacheStatus) {
	nameWidth := 0
	for _, status := range statuses {
		nameWidth = max(nameWidth, len(status.Name))
	}
	var b strings.Builder
	for _, status := range statuses {
		responses := fmt.Sprintf("%d responses", status.Responses)
		if status.Responses == 1 {
			responses = "1 response"
		}
		fmt.Fprintf(&b, "%-*s  %s  %s  %s\n", nameWidth, status.Name, responses, formatSize(status.Size), status.Dir)
	}
	writeMasked(a.stdout, a.outProfile, a.secrets, b.String())
}

// formatSize is size in bytes under 1024, else to one decimal in the largest of KiB … TiB it is at least 1 of.
func formatSize(size uint64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	value, unit := float64(size)/1024, 0
	for unit < len(units)-1 && value >= 1024 {
		value /= 1024
		unit++
	}
	// Eg: 1048575 bytes is 1023.999 KiB, which rounds to 1024.0, so it's written as 1.0 MiB.
	if unit < len(units)-1 && fmt.Sprintf("%.1f", value) == "1024.0" {
		value /= 1024
		unit++
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}
