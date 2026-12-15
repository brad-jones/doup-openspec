package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v93/github"
	"golang.org/x/sync/errgroup"
)

func (p *plugin) InspectBranches(ctx context.Context, params doupplugin.InspectBranchesParams,
) (doupplugin.RemoteBranches, error) {
	if err := p.ready(); err != nil {
		return doupplugin.RemoteBranches{}, err
	}

	repo, _, err := retry(ctx, p.retrier, func() (*github.Repository, *github.Response, error) {
		return p.gh.Repositories.Get(ctx, p.cfg.owner, p.cfg.name)
	})
	if err != nil {
		return doupplugin.RemoteBranches{}, p.failer.githubError("failed to get the repository", err)
	}
	defaultBranch := repo.GetDefaultBranch()
	defaultTip, err := p.defaultTip(ctx, defaultBranch)
	if err != nil {
		return doupplugin.RemoteBranches{}, err
	}

	branches, err := p.matchingBranches(ctx, params.HeadBranchPrefix)
	if err != nil {
		return doupplugin.RemoteBranches{}, err
	}

	// Each branch is compared by commit IDs, so every comparison is against the one default tip returned, & describes
	// the branch at exactly the tip returned for it, even when either moves meanwhile.
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(fanOut)
	for i := range branches {
		group.Go(func() error {
			comparison, err := p.compare(groupCtx, defaultTip, branches[i].Tip)
			if err != nil {
				return p.failer.githubError("failed to compare "+branches[i].Name+" to "+defaultBranch, err)
			}
			branches[i].Comparison = comparison
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return doupplugin.RemoteBranches{}, err
	}
	return doupplugin.RemoteBranches{DefaultBranch: defaultBranch, DefaultTip: defaultTip, Branches: branches}, nil
}

// defaultTip is the commit at the default branch's tip. A repository without one, eg: an empty one, is not found.
func (p *plugin) defaultTip(ctx context.Context, defaultBranch string) (string, error) {
	const message = "failed to get the default branch's tip"
	if defaultBranch == "" {
		return "", p.failer.fail(doupplugin.ErrNotFound, message, "the repository has no default branch")
	}
	ref, _, err := retry(ctx, p.retrier, func() (*github.Reference, *github.Response, error) {
		return p.gh.Git.GetRef(ctx, p.cfg.owner, p.cfg.name, "heads/"+defaultBranch)
	})
	var response *github.ErrorResponse
	if errors.As(err, &response) && statusOf(response) == http.StatusConflict {
		return "", p.failer.fail(doupplugin.ErrNotFound, message,
			append([]string{"the repository is empty"}, describe(response)...)...)
	}
	if err != nil {
		return "", p.failer.githubError(message, err)
	}
	return ref.GetObject().GetSHA(), nil
}

// matchingBranches are the branches whose names start with prefix, each with its tip & no comparison yet.
func (p *plugin) matchingBranches(ctx context.Context, prefix string) ([]doupplugin.RemoteBranch, error) {
	refs, _, err := retry(ctx, p.retrier, func() ([]*github.Reference, *github.Response, error) {
		return p.gh.Git.ListMatchingRefs(ctx, p.cfg.owner, p.cfg.name, "heads/"+prefix)
	})
	if err != nil {
		return nil, p.failer.githubError("failed to list the branches starting with "+prefix, err)
	}
	branches := []doupplugin.RemoteBranch{}
	for _, ref := range refs {
		name, ok := strings.CutPrefix(ref.GetRef(), "refs/heads/")
		// GitHub matches refs by prefix, but is filtered again in case it also returns anything else.
		if ok && strings.HasPrefix(name, prefix) && ref.GetObject().GetType() == "commit" {
			branches = append(branches, doupplugin.RemoteBranch{Name: name, Tip: ref.GetObject().GetSHA()})
		}
	}
	return branches, nil
}

// compare compares tip to defaultTip, through every page of commits. It is nil when GitHub can't compare them, eg:
// their histories are unrelated, or when it can't be complete, see fold.
func (p *plugin) compare(ctx context.Context, defaultTip, tip string) (*doupplugin.BranchComparison, error) {
	var commits []*github.RepositoryCommit
	var total, behindBy int
	opts := &github.ListOptions{PerPage: pageSize, Page: 1}
	for {
		page, resp, err := retry(ctx, p.retrier, func() (*github.CommitsComparison, *github.Response, error) {
			return p.gh.Repositories.CompareCommits(ctx, p.cfg.owner, p.cfg.name, defaultTip, tip, opts)
		})
		var response *github.ErrorResponse
		if errors.As(err, &response) && statusOf(response) == http.StatusNotFound {
			return nil, nil // No common ancestor, or commits GitHub no longer has.
		}
		if err != nil {
			return nil, err
		}
		if opts.Page == 1 {
			total, behindBy = page.GetTotalCommits(), page.GetBehindBy()
		}
		commits = append(commits, page.Commits...)
		if len(commits) >= total || len(page.Commits) == 0 || resp.NextPage == 0 {
			return fold(behindBy, total, commits), nil
		}
		opts.Page = resp.NextPage
	}
}

// fold turns a comparison's commits into the branch's authors & whether it is behind. It is nil when the authors can't
// all be known: a commit has no author email, or GitHub listed fewer commits than it counted. doup never touches a
// branch it can't vouch for.
func fold(behindBy, total int, commits []*github.RepositoryCommit) *doupplugin.BranchComparison {
	if len(commits) < total {
		return nil
	}
	authors := []string{}
	for _, commit := range commits {
		email := commit.GetCommit().GetAuthor().GetEmail()
		if email == "" {
			return nil
		}
		if !slices.Contains(authors, email) {
			authors = append(authors, email)
		}
	}
	slices.Sort(authors)
	return &doupplugin.BranchComparison{Authors: authors, Behind: behindBy > 0}
}
