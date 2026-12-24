package tests

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// Example_update is what `doup update [--dry-run]` does.
func Example_update() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	loaded, err := doupconfig.Load[doupconfig.DoupBotConfigFile]()
	if err != nil {
		fmt.Println(err)
		return
	}
	report := doupcore.Update(ctx, doupcore.Options{
		Bot:     loaded.Merged,
		Version: "1.2.3",
		DryRun:  true,
		Observer: func(e doupcore.Event) {
			if done, ok := e.(doupcore.ActionFinished); ok {
				fmt.Println(done.Action.Describe(), done.Outcome.Kind)
			}
		},
	})
	for _, repo := range report.Repos {
		for _, result := range repo.Actions {
			fmt.Printf("%s %s: %s\n", repo.Repo.Origin, result.Action.Describe(), result.Action.Reason)
		}
		if repo.Err != nil {
			fmt.Println(repo.Repo.Origin, repo.Err)
		}
	}
	if !report.Success() {
		fmt.Printf("%d repo(s) failed\n", len(report.FailedRepos()))
	}
}

// Example_updateLocal is what `doup update --local [DIR]` does.
func Example_updateLocal() {
	loaded, err := doupconfig.LoadBotOrDefault() // a bot config is optional
	if err != nil {
		fmt.Println(err)
		return
	}
	report, err := doupcore.UpdateLocal(context.Background(), ".", doupcore.Options{
		Bot: loaded.Merged, DryRun: true, AllowUnlocked: true,
	})
	if err != nil { // not a repo, no origin, or a broken config
		fmt.Println(err)
		return
	}
	fmt.Println(report.Success())
}

// Example_lock is what `doup lock [--upgrade [PLUGIN...]]` does.
func Example_lock() {
	report, err := doupcore.Lock(context.Background(), doupcore.LockOptions{Upgrade: []string{"bun"}})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, plugin := range report.Plugins {
		fmt.Printf("%-8s %s = %s:%s@%s\n", plugin.Status, plugin.Name, plugin.Image, plugin.Tag, plugin.Digest)
	}
	for _, entry := range report.Removed {
		fmt.Println("removed ", entry.Ref())
	}
}
