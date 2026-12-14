package tests

import (
	"context"
	"log"
	"os"
	"path/filepath"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

// update is the README's usage snippet, kept here so it always compiles.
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

// Example is compiled but never run, as it needs GitHub & a token.
func Example() {
	if err := update(context.Background(), os.Getenv("GITHUB_TOKEN"), []byte("...")); err != nil {
		log.Fatal(err)
	}
}
