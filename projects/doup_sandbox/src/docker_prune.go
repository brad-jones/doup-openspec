package src

import (
	"context"
	"errors"
	"fmt"

	ctypes "github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// prune removes the containers & networks doup left behind: those of every session with no reaper running, except
// this strategy's own. A doup that's still running without a reaper (ReaperOptions.Disabled) loses its containers
// too, so only prune when no other doup without a reaper is running.
func (s *dockerStrategy) prune(ctx context.Context) (PruneReport, error) {
	reapers, err := s.client.ContainerList(ctx, client.ContainerListOptions{
		Filters: make(client.Filters).Add("label", ReaperLabel).Add("status", string(ctypes.StateRunning)),
	})
	if err != nil {
		return PruneReport{}, fmt.Errorf("list the running reapers: %w", err)
	}
	live := map[string]bool{s.sess: true}
	for _, reaper := range reapers.Items {
		live[reaper.Labels[ReaperLabel]] = true
	}
	return s.removeWhere(ctx, func(session string) bool { return !live[session] })
}

// removeWhere removes the containers, then the networks, of every session matching remove. Reapers are left alone.
func (s *dockerStrategy) removeWhere(ctx context.Context, remove func(session string) bool) (PruneReport, error) {
	var report PruneReport
	var errs []error
	managed := make(client.Filters).Add("label", ManagedLabel)

	containers, err := s.client.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: managed})
	if err != nil {
		return report, fmt.Errorf("list doup's containers: %w", err)
	}
	for _, c := range containers.Items {
		session, ok := c.Labels[SessionLabel]
		if !ok || !remove(session) {
			continue
		}
		if err := s.removeLeftover(
			ctx,
			func(ctx context.Context) error { return s.removeContainer(ctx, c.ID) },
		); err != nil {
			errs = append(errs, err)
			continue
		}
		report.Containers = append(report.Containers, c.ID)
	}

	networks, err := s.client.NetworkList(ctx, client.NetworkListOptions{Filters: managed})
	if err != nil {
		return report, errors.Join(append(errs, fmt.Errorf("list doup's networks: %w", err))...)
	}
	for _, n := range networks.Items {
		session, ok := n.Labels[SessionLabel]
		if !ok || !remove(session) {
			continue
		}
		if err := s.removeLeftover(ctx, func(ctx context.Context) error {
			return s.removeNetwork(ctx, dockerNetwork(n.Name))
		}); err != nil {
			errs = append(errs, err)
			continue
		}
		report.Networks = append(report.Networks, n.Name)
	}
	return report, errors.Join(errs...)
}

// removeLeftover removes something, whatever ctx's state, logging a failure.
func (s *dockerStrategy) removeLeftover(ctx context.Context, remove func(context.Context) error) error {
	removeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
	defer cancel()
	if err := remove(removeCtx); err != nil {
		s.logger.WarnContext(ctx, "failed to remove a leftover", "error", err)
		return err
	}
	return nil
}
