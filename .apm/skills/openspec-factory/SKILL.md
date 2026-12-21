---
name: openspec-factory
description: >-
  Take a single prompt through the whole OpenSpec process unattended (explore, propose, ADRs, review, apply, verify,
  sync, archive, pull request) and end with a mergeable PR awaiting human review. Designed for Autopilot mode. Use when
  the user types "/openspec-factory", or asks for a topic to be taken from idea to pull request in one hit. Do not use
  it when the user wants to take part in the exploration, review the plan before it is built, or do only one OpenSpec
  step.
license: MIT
compatibility: Requires openspec CLI, the openspec-* skills, the adr, git-commit & watch-pr skills, and a way to run sub agents.
metadata:
  author: doup
  version: "1.0"
---

Run one topic through the whole OpenSpec workflow without a human in the loop, and finish with a pull request that is
ready for human review. Each phase is done by the skill that owns it. This skill only decides what to run, in what
order, and how to behave when nobody is there to answer questions.

**Authorization:** Invoking this skill authorizes every phase below, through to pushing a pull request. That overrides
the "planning only", "recommend a fresh session" and "wait for a new user request" guardrails of the skills it calls,
because it is the new user request. It does _not_ authorize merging the PR, and it does not authorize anything outside
this workflow.

**Autopilot rule:** Nobody is there to answer. Wherever a skill in this workflow says to ask the user, choose the option
you would have recommended, and **record the decision in the artifact it affects** (proposal assumptions, design
decision, or ADR), so a human reading the PR can see what was assumed and challenge it. This also applies to the
confirmation prompts of the skills you call (eg: "proceed?", "select a change"). The exceptions are the stop conditions
below, where stopping and asking is the point.

**Running commands:** This repo installs its tooling with pixi, so every `openspec`, `task`, `dprint` and `apm` command
in this skill, and in the skills it calls, is run as `pixi run -- <command>` (eg: `pixi run -- openspec list --json`).
Otherwise the CLI may be missing, or a different version to the skills.

**Committing:** Every commit in this workflow goes through the `git-commit` skill. Commits are signed via 1Password,
which times out when nobody is at the keyboard. Only when a commit fails on signing, retry that same command unsigned
with `git -c commit.gpgsign=false commit ...`, as `watch-pr` does. Never bypass hooks (`--no-verify`) or change the git
config.

**Store selection:** If the user names a store (a store is a standalone OpenSpec repo registered on this machine) or the
work lives in one, run `openspec store list --json` to discover registered store ids, then pass `--store <id>` on every
command that accepts it, and keep it for the rest of the workflow. Every unscoped command below is shorthand for that.
Without a store, commands act on the nearest local `openspec/` root.

The factory commits and pushes the checkout it runs in, so the planning root must be inside that checkout. Read the root
path from the `root` object of the `openspec list --json` project check below, and **stop before writing anything** if
it points outside the checkout you will push. A change in a separate store would be proposed, synced and archived there
but never reach this PR. The fresh reviewer and verifier sub agents resolve the root their own way, so this also
guarantees they look at the same one.

**Project check:** Before anything is written, run `openspec list --json` and read the JSON even if the command exits
non-zero. If `root` is an object, continue. If `"root": null`, stop and tell the user: never run `openspec init` and
never hand-create `openspec/` files. Note the active changes it lists, as step 7 relies on them.

**Input**: A prompt describing the topic. It may include a change name; otherwise derive a kebab-case one. If there is
no topic, you MUST ask the user for one, since there is nothing to work from.

**Steps**

1. **Decide whether the topic is a spec or ADR change**

   Not every request belongs in OpenSpec. Read `openspec/config.yaml`, `docs/decisions/README.md` and the main specs
   (`openspec list --specs --json`, then `openspec show "<spec-id>" --type spec` for those that look related), and judge
   the topic against them:
   - It changes **observable behavior** (what users, plugins or other systems see) -> it needs a change with delta
     specs.
   - It makes a **decision that outlives one change** (a language, library, protocol or architecture choice) -> it needs
     an ADR, usually alongside a change.
   - It is a bug fix that restores behavior the specs already describe, a refactor, a dependency bump, a typo or a docs
     only edit -> it needs neither.

   If it needs neither, **stop**. Do not create a change. Ask the user how they see the topic as a spec change, using
   the `ask_user` tool, and say what you found: which specs and ADRs you checked, and why none of them is affected. If
   the user answers, carry on from step 2 with their answer as part of the topic. If they decline, stop and report.

   Otherwise announce: "Using topic: <summary>" and the change name you derived.

2. **Prepare the branch**

   The final step pushes a PR, so the work needs a feature branch, and everything on it gets pushed. Find the default
   branch with `gh repo view --json defaultBranchRef -q .defaultBranchRef.name`. If you are already on a feature branch
   (eg: a worktree), reuse it only when it is clean for this run: `git --no-pager log <default>..HEAD` shows no commits,
   or only commits that belong to this topic, and `gh pr view` finds no PR, or only one for this same topic. Otherwise
   it may carry unrelated work or back another PR, so create a fresh branch named after the change from the default
   branch instead, and if you cannot (eg: the worktree is pinned to that branch), stop and tell the user. On the default
   branch, create a branch named after the change first. Never create a second branch when the current one qualifies.

   Check `git --no-pager status --short`. Unrelated uncommitted work must not end up in this PR: if there is any, stop
   and tell the user.

3. **Explore**

   Run the `openspec-explore` workflow on the topic. Its job is to investigate the codebase, the specs and the ADRs, and
   to reach decisions, so do the investigation thoroughly: read the relevant code, specs and ADRs, compare options, and
   surface the risks.

   Where explore would ask the user a question or offer options, pick the one you recommend and move on. Keep a running
   list of every decision made this way and why, with the alternatives you rejected. You will need it as the source for
   the proposal, design and ADRs.

   Explore is a thinking mode and must not write code. Do not stop to wait for the user to say they are done: end it
   when the open questions are settled.

   If exploring reveals the topic is bigger than one intent you can state in a sentence, split it: factory the first
   piece, and list the rest in the final report as follow-ups. Do not try to build several intents in one change.

   If exploring reveals that the topic needs neither a spec nor an ADR change after all, apply step 1's stop rule.

4. **Propose**

   Run the `openspec-propose` workflow with the change name, to create every artifact needed for implementation. Use the
   decisions from exploration as its answers to any questions.

   - If a change with that name already exists, continue it only if it is obviously the same work (it is the one named
     in the prompt, or you created it earlier in this run). Otherwise pick a different, distinct name.
   - If step 1 found the topic needs an ADR but no change in observable behavior, the change has no delta specs. Right
     after the change is created and before any artifact is written, add `skip_specs: true` to its `.openspec.yaml`,
     then confirm `openspec status --change "<name>" --json` reports the specs artifact as `skipped`. Do not write specs
     for it, and do not skip specs on any other grounds.
   - Record assumptions where the artifacts' templates put them, not in a separate file, and keep rationale and rejected
     alternatives in `design.md`.
   - Honor the project's `context` and `rules` from `openspec instructions`: keep technology choices out of specs, link
     to ADRs from `design.md` rather than restating them, and never plan compatibility shims or migrations for earlier
     doup versions.
   - Propose ends by telling the user to ask for the apply step. Ignore that, this skill is that request.

5. **Record the ADRs**

   Decide which of the decisions from exploration and `design.md` outlive this change or span capabilities. For each,
   run the `adr` skill. Follow its "Is it an ADR?" table, so a decision that only matters to this change stays in
   `design.md`.

   - **Mark each new ADR `accepted`** rather than `proposed`, with today's date, and record in its More Information that
     it was accepted as part of this change. It only takes effect when the PR merges, and a `proposed` ADR would need a
     follow up commit or PR to accept it. When you are superseding an ADR, set the old one to `superseded by ADR-NNNN`
     in the same way.
   - If the `adr` skill hits an unresolved question, follow the Autopilot rule: pick the recommended answer and state it
     in the ADR.
   - Update the ADR index, link each ADR from `design.md`, and run the formatter the `adr` skill names.
   - If no decision qualifies, do not invent an ADR. Say so in the final report.

   If an ADR was written after the other artifacts, re-read `design.md` and `tasks.md` and make sure they still agree
   with it.

6. **Validate and commit the plan**

   ```bash
   openspec validate "<name>" --type change --strict --json
   ```

   Read the JSON even if the command exits non-zero, and fix every issue before moving on. Then commit the plan (change
   artifacts and ADRs) with the `git-commit` skill, as its own commit, so it is reviewable apart from the code.

7. **Review the plan with fresh eyes (up to 5 rounds)**

   The review is only worth anything when the reviewer has none of your context. For each round:

   1. Start a **new** sub agent (never reuse one from an earlier round) whose prompt is **literally and only**:

      ```text
      /openspec-review-change
      ```

      No change name, no summary, no hints, no instructions about what to look for. Any extra words give the reviewer
      context the plan must stand without. If the sub agent comes back asking which change to review (it will if other
      active changes exist), answer with the change name and nothing else. If it comes back with QUESTIONs for the user,
      those are for you: answer them yourself under the Autopilot rule.
   2. Read its findings critically, one at a time, against the artifacts, the code and the ADRs. For each, decide:
      - **Agree**: it is a real gap or error. Revise through the `openspec-update-change` workflow, never by editing
        artifacts ad hoc, so the artifacts stay coherent with one another.
      - **Disagree**: you can justify the plan as written. Do not change it just to appease the reviewer. Instead,
        record the position where a future reader will look for it (a decision or a risk in `design.md`, or an
        assumption in the proposal), with the reasoning. If the same concern is bound to be raised again, the written
        reasoning is what answers it.
      - Findings that change an ADR go through the `adr` skill, under step 5's rules.
   3. Re-run `openspec validate "<name>" --type change --strict --json` and fix any issue. Commit the revisions with the
      `git-commit` skill.
   4. Decide whether to go again.

   **Stop reviewing** when any of these is true:
   - The reviewer reports no CRITICAL or WARNING findings and no QUESTIONs ("Plan holds up").
   - You are going in circles: the reviewer repeats a concern you already answered in the artifacts, or your revisions
     keep reintroducing earlier findings.
   - You have run **5** rounds. Keep count.

   If you stop with CRITICAL findings or unanswered QUESTIONs still open, **do not continue to implement.** A plan the
   reviewer says cannot be built, or that hinges on intent or constraints nobody has stated, is not ready; skip ahead to
   the final report and say what remains. Under the Autopilot rule you answer QUESTIONs yourself, so a QUESTION only
   stays open when you cannot support an answer from the repository, the specs and the ADRs. Continue once the answer is
   recorded in the artifacts. WARNINGs and SUGGESTIONs you declined are fine, as long as their reasoning is written down
   in the artifacts.

8. **Apply**

   Run the `openspec-apply-change` workflow yourself, in this session, for every task, using the change's artifacts as
   the source of truth. Obey the repo's instructions for the code you touch (eg: the Go module layout, CGO, tidiness),
   run the repo's own checks through the Taskfile (`task --list`) and fix what they find.

   - If implementing reveals the plan is wrong, revise it with `openspec-update-change` (and the `adr` skill for ADRs),
     then continue. Do not let the code and the artifacts drift apart.
   - If a task is blocked by a decision, follow the Autopilot rule. If it is not a decision (a missing credential, an
     unreachable service), stop and report rather than faking it.
   - Do not disable, skip or loosen a test or check to make it pass.
   - Every task must end up marked complete (`- [x]`). Commit in logical, reviewable pieces with the `git-commit` skill
     as you go, not in one commit at the end.

9. **Verify with fresh eyes (one round)**

   Start a **new** sub agent whose prompt is **literally and only**:

   ```text
   /openspec-verify-change
   ```

   For the same reason as in step 7, add nothing. Answer a request to choose a change with the change name alone.

   Check the report before relying on it: it must name this change and be a finished verification (it reports on
   completeness, correctness and coherence, not just a selection prompt or an error). A sub agent that failed, verified
   a different change or returned no report has verified nothing, so start one new sub agent in its place with the same
   bare prompt. This is a retry of the one round, not a second round. If that also fails, stop and report instead of
   syncing and archiving.

   Then deal with the report yourself, in this session:
   - Fix every CRITICAL issue, and every WARNING and SUGGESTION you agree with. Where you disagree, record the reasoning
     in the artifacts (see step 7), do not silently drop it.
   - If a fix changes what was planned, revise the artifacts first with `openspec-update-change`.
   - Re-run the repo's checks and `openspec validate "<name>" --type change --strict --json`. Commit the fixes.

   Verify only once. Do not start a second verification round, and do not loop on the result.

10. **Sync the specs**

    Run the `openspec-sync-specs` workflow for the change, so the main specs hold the new requirements. Commit the
    result. If the change has no delta specs, skip this and say so. If the sync fails or reports a blocker (eg: a delta
    that no longer matches its baseline), stop and report: never go on to archive deltas that were not synced.

11. **Archive**

    Run the `openspec-archive-change` workflow. Its own preflight re-assesses the sync state, so a finished sync shows
    up there as already synced: choose "Archive now". Never choose "Archive without syncing" for a change that has delta
    specs. If its preflight finds a sync-blocker or a destination collision, stop and report rather than cancelling
    quietly or working around it. Follow the Autopilot rule for its other prompts, with one exception: **do not archive
    over incomplete tasks or incomplete artifacts.** If it warns about either, go back and finish them instead of
    confirming. Check that every lasting decision in `design.md` is recorded as an ADR and that the ADR index is
    current, as the project's archive guidance asks. Commit the result.

12. **Push the PR**

    Run the `watch-pr` workflow. It pushes the branch, opens the PR, waits for CI & the Copilot, Claude & Codex reviews
    and addresses their feedback. Follow it, including its stop conditions and its rule never to merge.

    The fixes `watch-pr` makes come after verification, sync and archive, and it does not reconcile the artifacts. A fix
    must preserve the verified behavior and the design. If one would change either, do not push it: stop and report, so
    a human can reconcile the specs, the ADRs and the archived change first.

    The PR body must carry a "Produced by openspec-factory" section: say it was produced unattended, link the change and
    every ADR, list the autopilot decisions from steps 3 to 5 that a human most needs to confirm, and list the review
    findings you declined with your reasons. Pass it to PR creation when `watch-pr` opens a new PR. When the branch
    already had a PR, `watch-pr` skips creation, so add the section yourself with `gh pr edit --body`, replacing only a
    previous factory section and preserving the rest of the body.

**Output**

When the workflow ends, for any reason, show:

- The topic, the change name and the schema
- Whether it needed a spec or ADR change, and why
- ADRs created or superseded, or "none" and why
- Decisions made on the user's behalf, which they should confirm
- Review rounds run, findings agreed and declined (with the reasoning), and why reviewing stopped
- The verification result, and what was fixed
- Whether specs were synced and the change archived
- The PR URL, CI state and the outcome of the AI reviews (Copilot, Claude & Codex)
- Anything left that needs a human, and follow-up changes split off in step 3

**Guardrails**

- Never merge the PR. That is the user's decision, as in `watch-pr`.
- Never do an OpenSpec step by hand when its skill exists. Run the skill, so its checks and CLI calls still happen.
- Never skip a phase to save time. The only exceptions are the ones named above: no delta specs means no sync, and no
  qualifying decision means no ADR.
- Reviewer and verifier sub agents get the bare slash command, nothing else, and are never reused. Never review or
  verify your own work as a substitute, and never edit anything on their behalf.
- Every autopilot decision lands in an artifact. Never resolve an "ask the user" step with an unrecorded guess.
- Push back on a finding only when you can write down why in the artifacts, never just to defend your work.
- Stop and ask (or report) rather than press on when: the topic needs no spec or ADR, review leaves CRITICAL findings or
  unanswered QUESTIONs, unrelated uncommitted work is present, a task is blocked on something that is not a decision, or
  `watch-pr` hits one of its own stop conditions.
- Keep to the project rules in `AGENTS.md`: no backwards compatibility, never hand-edit generated harness files (only
  `.apm/` and `apm install`), and conventional commits via `git-commit`.
- Clean up any temporary files you created before the PR is pushed.
