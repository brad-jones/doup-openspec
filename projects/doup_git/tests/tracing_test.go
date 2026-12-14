package tests

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

func TestTracesOneSpanPerOperationWithoutCredentials(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })

	f := newFixture(t)
	f.commit("feature", "amy@example.com", "more")
	// The URL's own password is never used, as the auth header is sent up front, but must still never be traced.
	url := strings.Replace(serveHTTP(t, f, "x-access-token", "hunter2"), "://", "://me:url-secret@", 1)
	ctx := context.Background()

	repo, err := doupgit.Clone(ctx, doupgit.CloneOptions{
		URL: url, Destination: f.path("clone"), Depth: 1,
		Auth: doupgit.HTTPSAuth{User: "x-access-token", Pass: "hunter2"},
	})
	require.NoError(t, err)
	_, err = doupgit.DiscoverLocal(ctx, repo.Path())
	require.NoError(t, err)
	heads, err := repo.RemoteHeads(ctx)
	require.NoError(t, err)
	_, err = repo.BranchStatus(ctx, "feature")
	require.NoError(t, err)
	_, err = repo.BranchStatusIsolated(ctx, "feature", heads)
	require.NoError(t, err)

	worktree, err := repo.WorktreeAdd(ctx, branch)
	require.NoError(t, err)
	write(t, worktree, "README", "three\n")
	_, err = worktree.Commit(ctx, "x")
	require.NoError(t, err)
	require.NoError(t, worktree.PushForce(ctx))
	require.NoError(t, worktree.Remove(ctx))
	worktree, err = repo.WorktreeAddAt(ctx, "doup/other", "")
	require.NoError(t, err)
	require.NoError(t, worktree.Remove(ctx))

	require.NoError(t, repo.DeleteRemoteBranch(ctx, branch))
	require.NoError(t, repo.DeleteRemoteBranchAt(ctx, "feature", heads.BranchTips["feature"]))
	var refused *doupgit.DeleteDefaultBranchError
	require.ErrorAs(t, repo.DeleteRemoteBranch(ctx, "main"), &refused)

	spans := recorder.Ended()
	var names []string
	for _, span := range spans {
		names = append(names, span.Name())
		assert.False(t, span.Parent().IsValid(), "%s is a span of its own, not nested in another", span.Name())
		for _, attr := range span.Attributes() {
			value := attr.Value.String()
			assert.NotContains(t, value, "hunter2", "%s's %s", span.Name(), attr.Key)
			assert.NotContains(t, value, "url-secret", "%s's %s", span.Name(), attr.Key)
			if attr.Key == "git.url" {
				assert.Equal(t, doupgit.RedactURL(url), value, span.Name())
			}
		}
		for _, event := range span.Events() {
			for _, attr := range event.Attributes {
				assert.NotContains(t, attr.Value.String(), "hunter2", span.Name())
				assert.NotContains(t, attr.Value.String(), "url-secret", span.Name())
			}
		}
	}
	assert.Equal(t, []string{
		"git.clone",
		"git.discover_local",
		"git.remote_heads",
		"git.branch_status",
		"git.branch_status_isolated",
		"git.worktree_add",
		"git.commit",
		"git.push_force",
		"git.worktree_remove",
		"git.worktree_add_at",
		"git.worktree_remove",
		"git.delete_remote_branch",
		"git.delete_remote_branch_at",
		"git.delete_remote_branch",
	}, names)

	last := spans[len(spans)-1]
	assert.Equal(t, codes.Error, last.Status().Code)
	assert.Contains(t, last.Attributes(), attribute.String("git.branch", "main"))
	for _, span := range spans[:len(spans)-1] {
		assert.Equal(t, codes.Unset, span.Status().Code, span.Name())
	}
}
