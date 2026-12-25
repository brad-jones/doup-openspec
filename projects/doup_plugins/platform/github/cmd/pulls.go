package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v94/github"
	"golang.org/x/sync/errgroup"
)

// pageSize is the most items GitHub returns per page.
const pageSize = 100

// fanOut is how many branches a call looks up at once. Requests are also limited process-wide, see maxInFlight.
const fanOut = 4

func (p *plugin) CreatePr(ctx context.Context, params doupplugin.CreatePrParams) (doupplugin.PullRequest, error) {
	if err := p.ready(); err != nil {
		return doupplugin.PullRequest{}, err
	}
	if err := checkContent(params.HeadBranch, true, params.Content); err != nil {
		return doupplugin.PullRequest{}, err
	}
	body := prBody(params.Content)
	pr, _, err := retry(ctx, p.retrier, func() (*github.PullRequest, *github.Response, error) {
		return p.gh.PullRequests.Create(ctx, p.cfg.owner, p.cfg.name, github.CreatePullRequest{
			Title: &params.Content.Title,
			Head:  params.HeadBranch,
			Base:  params.Content.BaseBranch,
			Body:  &body,
		})
	})
	if err != nil {
		return doupplugin.PullRequest{}, p.failer.githubError("failed to create the pull request", err)
	}
	return toPullRequest(pr), nil
}

func (p *plugin) UpdatePr(ctx context.Context, params doupplugin.UpdatePrParams) (doupplugin.PullRequest, error) {
	if err := p.ready(); err != nil {
		return doupplugin.PullRequest{}, err
	}
	if err := checkNumber(params.Number); err != nil {
		return doupplugin.PullRequest{}, err
	}
	if err := checkContent("", false, params.Content); err != nil {
		return doupplugin.PullRequest{}, err
	}
	body := prBody(params.Content)
	pr, _, err := retry(ctx, p.retrier, func() (*github.PullRequest, *github.Response, error) {
		return p.gh.PullRequests.Edit(ctx, p.cfg.owner, p.cfg.name, int(params.Number), &github.PullRequest{
			Title: &params.Content.Title,
			Body:  &body,
			Base:  &github.PullRequestBranch{Ref: &params.Content.BaseBranch},
		})
	})
	if err != nil {
		return doupplugin.PullRequest{}, p.failer.githubError(
			fmt.Sprintf("failed to update pull request %d", params.Number), err)
	}
	return toPullRequest(pr), nil
}

func (p *plugin) ClosePr(ctx context.Context, params doupplugin.ClosePrParams) (doupplugin.PullRequest, error) {
	if err := p.ready(); err != nil {
		return doupplugin.PullRequest{}, err
	}
	if err := checkNumber(params.Number); err != nil {
		return doupplugin.PullRequest{}, err
	}
	number := int(params.Number)

	// The comment is posted first: when it can't be, the pull request is left open.
	if params.Comment != nil && strings.TrimSpace(*params.Comment) != "" {
		comment := github.IssueCommentRequest{Body: truncate(*params.Comment)}
		_, _, err := retry(ctx, p.retrier, func() (*github.IssueComment, *github.Response, error) {
			return p.gh.Issues.CreateComment(ctx, p.cfg.owner, p.cfg.name, number, comment)
		})
		if err != nil {
			return doupplugin.PullRequest{}, p.failer.githubError(
				fmt.Sprintf("failed to comment on pull request %d, so it was left open", number), err)
		}
	}

	closed := "closed"
	pr, _, err := retry(ctx, p.retrier, func() (*github.PullRequest, *github.Response, error) {
		return p.gh.PullRequests.Edit(ctx, p.cfg.owner, p.cfg.name, number, &github.PullRequest{State: &closed})
	})
	if err != nil {
		return doupplugin.PullRequest{}, p.failer.githubError(
			fmt.Sprintf("failed to close pull request %d", number), err)
	}
	return toPullRequest(pr), nil
}

func (p *plugin) ListOpenPrs(
	ctx context.Context,
	params doupplugin.ListOpenPrsParams,
) ([]doupplugin.PullRequest, error) {
	if err := p.ready(); err != nil {
		return nil, err
	}
	prs, err := p.listPrs(ctx, &github.PullRequestListOptions{State: "open"}, func(pr *github.PullRequest) bool {
		return strings.HasPrefix(pr.GetHead().GetRef(), params.HeadBranchPrefix)
	})
	if err != nil {
		return nil, p.failer.githubError("failed to list the open pull requests", err)
	}
	return prs, nil
}

func (p *plugin) ListClosedPrs(ctx context.Context, params doupplugin.ListClosedPrsParams,
) ([]doupplugin.PullRequest, error) {
	if err := p.ready(); err != nil {
		return nil, err
	}
	branches := unique(params.HeadBranches)
	found := make([][]doupplugin.PullRequest, len(branches))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(fanOut)
	for i, branch := range branches {
		group.Go(func() error {
			opts := &github.PullRequestListOptions{State: "closed", Head: p.cfg.owner + ":" + branch}
			prs, err := p.listPrs(groupCtx, opts, func(pr *github.PullRequest) bool {
				return pr.MergedAt == nil && pr.GetHead().GetRef() == branch
			})
			if err != nil {
				return p.failer.githubError(fmt.Sprintf("failed to list the closed pull requests of %s", branch), err)
			}
			found[i] = prs
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	prs := []doupplugin.PullRequest{}
	for _, branchPrs := range found {
		prs = append(prs, branchPrs...)
	}
	return prs, nil
}

// ListNewPrs lists the repository's pull requests newest first, of every state, stopping at the first one created
// before since, so a busy repository is read a page or two deep rather than in full.
func (p *plugin) ListNewPrs(ctx context.Context, params doupplugin.ListNewPrsParams,
) ([]doupplugin.PullRequest, error) {
	if err := p.ready(); err != nil {
		return nil, err
	}
	since, err := time.Parse(time.RFC3339, params.Since)
	if err != nil {
		return nil, invalidInput(fmt.Sprintf("since %q must be an RFC 3339 time, eg: 2026-12-24T10:00:00Z", params.Since))
	}
	opts := &github.PullRequestListOptions{State: "all", Sort: "created", Direction: "desc"}
	prs, err := p.listPrsUntil(ctx, opts,
		func(pr *github.PullRequest) bool {
			return strings.HasPrefix(pr.GetHead().GetRef(), params.HeadBranchPrefix)
		},
		func(pr *github.PullRequest) bool { return pr.GetCreatedAt().Before(since) })
	if err != nil {
		return nil, p.failer.githubError("failed to list the new pull requests", err)
	}
	return prs, nil
}

// listPrs lists every page of the repository's pull requests matching opts, keeping those keep accepts whose head
// branch is in the repository itself, ie: not a fork's.
func (p *plugin) listPrs(ctx context.Context, opts *github.PullRequestListOptions, keep func(*github.PullRequest) bool,
) ([]doupplugin.PullRequest, error) {
	return p.listPrsUntil(ctx, opts, keep, func(*github.PullRequest) bool { return false })
}

// listPrsUntil is listPrs, except that it stops, reading no further page, at the first pull request stop accepts,
// which isn't kept.
func (p *plugin) listPrsUntil(ctx context.Context, opts *github.PullRequestListOptions,
	keep, stop func(*github.PullRequest) bool,
) ([]doupplugin.PullRequest, error) {
	opts.PerPage = pageSize
	prs := []doupplugin.PullRequest{}
	for {
		page, resp, err := retry(ctx, p.retrier, func() ([]*github.PullRequest, *github.Response, error) {
			return p.gh.PullRequests.List(ctx, p.cfg.owner, p.cfg.name, opts)
		})
		if err != nil {
			return nil, err
		}
		for _, pr := range page {
			if stop(pr) {
				return prs, nil
			}
			if p.ownBranch(pr) && keep(pr) {
				prs = append(prs, toPullRequest(pr))
			}
		}
		if resp.NextPage == 0 {
			return prs, nil
		}
		opts.Page = resp.NextPage
	}
}

// ownBranch reports whether pr's head branch is in the configured repository. A pull request from a fork, or from a
// deleted one, isn't.
func (p *plugin) ownBranch(pr *github.PullRequest) bool {
	repo := pr.GetHead().GetRepo()
	return repo != nil && strings.EqualFold(repo.GetFullName(), p.cfg.repository)
}

// toPullRequest is pr as the platform interface describes it, its version & fingerprint read from its body.
func toPullRequest(pr *github.PullRequest) doupplugin.PullRequest {
	return doupplugin.PullRequest{
		Number:      int64(pr.GetNumber()),
		URL:         pr.GetHTMLURL(),
		HeadBranch:  pr.GetHead().GetRef(),
		BaseBranch:  pr.GetBase().GetRef(),
		Version:     readMarker(pr.GetBody(), versionKey),
		Fingerprint: readMarker(pr.GetBody(), fingerprintKey),
	}
}

func checkNumber(number int64) error {
	if number <= 0 {
		return invalidInput(fmt.Sprintf("the pull request number %d must be positive", number))
	}
	return nil
}

// unique is values without duplicates, in the order each was first given.
func unique(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}
