#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { appendFile } from "node:fs/promises";
import { Octokit } from "octokit";
import { codexLogin, fetchThreads, log, parseRepo, type Thread } from "./codex-resolve";
import { readMergeable, settle, type SettleResult } from "./pr-mergeable";

export const claudeLogin = "claude[bot]";
export const copilotLogin = "copilot-pull-request-reviewer[bot]";
const claudeMarker = "<!-- claude-caveman-review -->";
const codexTrigger = "@codex review";
const approvalMarker = "<!-- auto-approve -->";

const minute = 60_000;
// Copilot's run, & Codex's eyes reaction, show up within this long of the review being requested, or they never will.
export const startGrace = 2 * minute;

export type Reviewer = "Claude" | "Copilot" | "Codex";
export type Status = "pending" | "absent" | "happy" | "concerns";
export type Verdict = { reviewer: Reviewer; status: Status; note: string };

export type Comment = { id: number; login: string; body: string; createdAt: number };
export type Review = { login: string; body: string; commitId: string };
export type CopilotRun = { status: string; conclusion: string | null; updatedAt: number };

// Everything the verdicts are worked out from, so working them out needs no network.
export type Snapshot = {
  head: string;
  // When the `review` job started, & when it asked Copilot, ie: the earliest a reviewer could have been triggered.
  reviewStartedAt: number;
  copilotRequestedAt: number;
  comments: Comment[];
  reviews: Review[];
  copilotRun?: CopilotRun;
  // The logins that reacted with 👀 to the `@codex review` comment right now.
  codexEyes: string[];
};

// What has to be remembered between polls.
export type Memory = { codexEyesSeen?: boolean };

// The text of every heading in a body, in order. A reviewer writes it in Markdown (`### 🟢 No open issues`) or, at
// times, in HTML (`<h3>🟢 No open issues</h3>`), whose inner tags (eg: `<strong>`) are dropped.
const headings = (body: string) =>
  [...body.matchAll(/^###\s+(.+)$|<h3\b[^>]*>([\s\S]*?)<\/h3>/gim)]
    .map((_) => (_[1] ?? _[2] ?? "").replace(/<[^>]*>/g, "").replace(/\s+/g, " ").trim());

// Whether a body has a heading like `### 🟢 No open issues`, whatever its emoji.
const hasHeading = (body: string, text: string) => {
  const re = new RegExp(`^(?:\\p{Extended_Pictographic}\\uFE0F?\\s*)?${text}\\b`, "u");
  return headings(body).some((_) => re.test(_));
};

const firstHeading = (body: string) => headings(body).find(Boolean) ?? "no summary heading";

export function judgeClaude(s: Snapshot): Verdict {
  // Claude runs inside the `review` job, so once it is over a summary that isn't there never will be.
  const summary = s.comments.filter((_) =>
    _.login === claudeLogin && _.body.startsWith(claudeMarker) && _.createdAt >= s.reviewStartedAt
  ).at(-1);
  if (!summary) return { reviewer: "Claude", status: "absent", note: "posted no summary" };
  const happy = hasHeading(summary.body, "No open issues");
  return { reviewer: "Claude", status: happy ? "happy" : "concerns", note: firstHeading(summary.body) };
}

export function judgeCopilot(s: Snapshot, now: number, grace = startGrace): Verdict {
  const review = s.reviews.filter((_) => _.login === copilotLogin && _.commitId === s.head).at(-1);
  if (review) {
    if (/unable to review/i.test(review.body)) {
      return { reviewer: "Copilot", status: "absent", note: "was unable to review" };
    }
    const happy = hasHeading(review.body, "Approval recommended");
    return { reviewer: "Copilot", status: happy ? "happy" : "concerns", note: firstHeading(review.body) };
  }

  // No review yet, so its Actions run says whether one is coming.
  const run = s.copilotRun;
  if (!run) {
    return now - s.copilotRequestedAt >= grace
      ? { reviewer: "Copilot", status: "absent", note: "never started a review" }
      : { reviewer: "Copilot", status: "pending", note: "waiting for its review to start" };
  }
  if (run.status !== "completed") return { reviewer: "Copilot", status: "pending", note: "is reviewing" };
  if (run.conclusion !== "success") {
    return { reviewer: "Copilot", status: "absent", note: `review run ${run.conclusion}` };
  }
  // The run succeeded, so the review is posted or about to be.
  return now - run.updatedAt >= grace
    ? { reviewer: "Copilot", status: "absent", note: "finished without posting a review" }
    : { reviewer: "Copilot", status: "pending", note: "is posting its review" };
}

export function findCodexTrigger(comments: Comment[], since: number): Comment | undefined {
  return comments.filter((_) => _.body.trim() === codexTrigger && _.createdAt >= since).at(-1);
}

export function parseCodexState(
  body: string,
): { commit: string; findings: boolean | null; completed: boolean } | undefined {
  const json = /<!-- codex-review-state:v1 (\{.*\}) -->/.exec(body)?.[1];
  if (!json) return undefined;
  try {
    const review = JSON.parse(json).code_review;
    return {
      commit: String(review?.commit_sha ?? ""),
      findings: typeof review?.has_any_findings === "boolean" ? review.has_any_findings : null,
      completed: review?.status === "completed",
    };
  } catch {
    return undefined;
  }
}

// The first line of the receipt comment, eg: "Codex Review: Didn't find any major issues. Keep them coming!".
const codexReceipt = (body: string) => /^Codex Review:.*$/m.exec(body)?.[0];

export function judgeCodex(s: Snapshot, now: number, memory: Memory, grace = startGrace): Verdict {
  const trigger = findCodexTrigger(s.comments, s.reviewStartedAt);
  if (!trigger) return { reviewer: "Codex", status: "absent", note: "was never asked to review" };

  const theirs = s.comments.filter((_) => _.login === codexLogin && _.createdAt >= trigger.createdAt);

  // Codex edits one state comment in place, so it names the commit it last reviewed.
  const state = theirs.map((_) => parseCodexState(_.body)).filter((_) => _?.completed && _.commit === s.head).at(-1);
  if (state) {
    const receipt = theirs.map((_) => codexReceipt(_.body)).filter(Boolean).at(-1);
    return state.findings === false
      ? { reviewer: "Codex", status: "happy", note: receipt ?? "found no issues" }
      : { reviewer: "Codex", status: "concerns", note: "found issues" };
  }
  // Without a state comment, fall back on the receipt Codex posts when it finds nothing.
  const reviewedSha = /Reviewed commit:\**\s*`(\w+)`/;
  const clean = theirs.find((_) => /Didn't find any major issues/.test(_.body) && reviewedSha.test(_.body));
  const sha = clean && reviewedSha.exec(clean.body)?.[1];
  if (clean && sha && s.head.startsWith(sha)) {
    return { reviewer: "Codex", status: "happy", note: codexReceipt(clean.body) ?? "found no issues" };
  }
  const review = s.reviews.find((_) => _.login === codexLogin && _.commitId === s.head);
  if (review) return { reviewer: "Codex", status: "concerns", note: "found issues" };

  if (theirs.some((_) => /create a Codex account/i.test(_.body))) {
    return { reviewer: "Codex", status: "absent", note: "has no account to review with" };
  }
  if (s.codexEyes.includes(codexLogin)) memory.codexEyesSeen = true;

  // Once it has reacted it gives no other sign of progress, so it is waited for until the deadline. It removes the 👀
  // after posting, so a 👀 that was seen & is now gone is not a reason to stop waiting.
  if (memory.codexEyesSeen) return { reviewer: "Codex", status: "pending", note: "is reviewing" };
  return now - trigger.createdAt >= grace
    ? { reviewer: "Codex", status: "absent", note: "never started a review" }
    : { reviewer: "Codex", status: "pending", note: "waiting for its review to start" };
}

export function evaluate(s: Snapshot, now: number, memory: Memory, grace = startGrace): Verdict[] {
  return [judgeClaude(s), judgeCopilot(s, now, grace), judgeCodex(s, now, memory, grace)];
}

// At the deadline whoever is still pending is not coming.
export function giveUp(verdicts: Verdict[]): Verdict[] {
  return verdicts.map((_) =>
    _.status === "pending" ? { ..._, status: "absent", note: `${_.note}, gave up waiting` } : _
  );
}

export type Decision = { approve: boolean; result: string; reason: string };

export function decide(verdicts: Verdict[], openThreads: Pick<Thread, "path" | "line">[]): Decision {
  if (openThreads.length > 0) {
    return {
      approve: false,
      result: "unresolved-threads",
      reason: `${openThreads.length} review thread(s) are unresolved.`,
    };
  }
  const landed = verdicts.filter((_) => _.status === "happy" || _.status === "concerns");
  if (landed.length === 0) return { approve: false, result: "no-reviews", reason: "No reviewer returned a review." };
  const concerned = landed.filter((_) => _.status === "concerns").map((_) => _.reviewer);
  if (concerned.length > 0) {
    return {
      approve: false,
      result: `concerns:${concerned.join(",")}`,
      reason: `${concerned.join(" & ")} still has concerns.`,
    };
  }
  return { approve: true, result: "approved", reason: "Every review that landed is happy & no review thread is open." };
}

// The last word before approving: a PR that conflicts with its base, or that GitHub can't say can merge, isn't approved.
export function refuseConflicts(decision: Decision, mergeable: SettleResult): Decision {
  if (!decision.approve || mergeable.result === "mergeable") return decision;
  const base = mergeable.base || "the base branch";
  return mergeable.result === "conflicting"
    ? {
      approve: false,
      result: "conflicting",
      reason: `The PR conflicts with \`${base}\`. Rebase it onto \`origin/${base}\` & push.`,
    }
    : {
      approve: false,
      result: "undetermined",
      reason: `GitHub couldn't settle whether the PR can merge into \`${base}\`.`,
    };
}

// How long to wait for GitHub to settle `mergeable` before approving. The gate before the reviews already waited for
// it, so it is only unsettled now if the base moved during the reviews.
const mergeableLimitMs = 2 * minute;

export function approvalBody(verdicts: Verdict[]): string {
  const lines = verdicts.map((_) => `- ${_.reviewer}: ${_.status === "absent" ? "no review, " : ""}${_.note}`);
  return `${approvalMarker}\nEvery review that landed is happy & no review thread is open.\n\n${lines.join("\n")}`;
}

type Ctx = { octokit: Octokit; owner: string; repo: string; pr: number; runId?: number };

const time = (iso: string | null | undefined) => iso ? Date.parse(iso) : 0;

async function fetchSnapshot(ctx: Ctx, head: string, jobTimes: { started: number; copilotRequested: number }) {
  const base = { owner: ctx.owner, repo: ctx.repo };
  const comments: Comment[] = (await ctx.octokit.paginate(ctx.octokit.rest.issues.listComments, {
    ...base,
    issue_number: ctx.pr,
    per_page: 100,
  })).map((_) => ({ id: _.id, login: _.user?.login ?? "", body: _.body ?? "", createdAt: time(_.created_at) }));

  const reviews: Review[] = (await ctx.octokit.paginate(ctx.octokit.rest.pulls.listReviews, {
    ...base,
    pull_number: ctx.pr,
    per_page: 100,
  })).map((_) => ({ login: _.user?.login ?? "", body: _.body ?? "", commitId: _.commit_id ?? "" }));

  const runs = await ctx.octokit.paginate(ctx.octokit.rest.actions.listWorkflowRunsForRepo, {
    ...base,
    event: "dynamic",
    head_sha: head,
    per_page: 100,
  });
  const run = runs.filter((_) => /copilot/i.test(`${_.name} ${_.display_title}`))
    .sort((a, b) => time(a.created_at) - time(b.created_at)).at(-1);

  const trigger = findCodexTrigger(comments, jobTimes.started);
  const codexEyes = trigger
    ? (await ctx.octokit.paginate(ctx.octokit.rest.reactions.listForIssueComment, {
      ...base,
      comment_id: trigger.id,
      per_page: 100,
    })).filter((_) => _.content === "eyes").map((_) => _.user?.login ?? "")
    : [];

  return {
    head,
    reviewStartedAt: jobTimes.started,
    copilotRequestedAt: jobTimes.copilotRequested,
    comments,
    reviews,
    copilotRun: run
      ? { status: run.status ?? "", conclusion: run.conclusion, updatedAt: time(run.updated_at) }
      : undefined,
    codexEyes,
  } satisfies Snapshot;
}

// When this run's `review` job started, & when it asked Copilot. Without a run (eg: run by hand) every review counts.
async function reviewJobTimes(ctx: Ctx) {
  if (!ctx.runId) return { started: 0, copilotRequested: 0 };
  const jobs = await ctx.octokit.paginate(ctx.octokit.rest.actions.listJobsForWorkflowRun, {
    owner: ctx.owner,
    repo: ctx.repo,
    run_id: ctx.runId,
    per_page: 100,
  });
  const job = jobs.find((_) => _.name === "review");
  if (!job) throw new Error(`Run ${ctx.runId} has no "review" job.`);
  const started = time(job.started_at);
  const step = job.steps?.find((_) => /Request Copilot Review/.test(_.name));
  return { started, copilotRequested: time(step?.completed_at) || started };
}

export type Options = {
  repo?: string;
  pr: number;
  runId?: number;
  dryRun?: boolean;
  intervalSeconds: number;
  maxWaitSeconds: number;
  startGraceSeconds: number;
  approver?: string;
};

export async function autoApprove(opts: Options): Promise<Decision> {
  const repo = opts.repo || (await $`gh repo view --json nameWithOwner --jq .nameWithOwner`.text()).trim();
  const { owner, name } = parseRepo(repo);
  const token = Bun.env["GITHUB_TOKEN"] || (await $`gh auth token`.text()).trim();
  const ctx: Ctx = { octokit: new Octokit({ auth: token }), owner, repo: name, pr: opts.pr, runId: opts.runId };
  const approver = opts.approver ?? "github-actions[bot]";

  const { data: pr } = await ctx.octokit.rest.pulls.get({ owner, repo: name, pull_number: opts.pr });
  if (pr.state !== "open") {
    return finish({ approve: false, result: "closed", reason: `${repo}#${opts.pr} is ${pr.state}.` }, []);
  }
  const head = pr.head.sha;
  log(`Waiting for the reviews of ${repo}#${opts.pr} at ${head.slice(0, 8)}.`);

  const jobTimes = await reviewJobTimes(ctx);
  const memory: Memory = {};
  const deadline = Date.now() + opts.maxWaitSeconds * 1000;
  let verdicts: Verdict[];
  for (;;) {
    verdicts = evaluate(await fetchSnapshot(ctx, head, jobTimes), Date.now(), memory, opts.startGraceSeconds * 1000);
    log(verdicts.map((_) => `${_.reviewer}: ${_.status} (${_.note})`).join("; "));
    if (verdicts.every((_) => _.status !== "pending")) break;
    if (Date.now() >= deadline) {
      verdicts = giveUp(verdicts);
      break;
    }
    await Bun.sleep(opts.intervalSeconds * 1000);
  }

  const threads = (await fetchThreads(ctx.octokit, owner, name, opts.pr)).filter((_) => !_.isResolved);
  let decision = decide(verdicts, threads);
  if (!decision.approve) return finish(decision, verdicts, threads);

  // A push while waiting makes these reviews stale, & the push runs this job again.
  const { data: now } = await ctx.octokit.rest.pulls.get({ owner, repo: name, pull_number: opts.pr });
  if (now.head.sha !== head) {
    return finish({ approve: false, result: "superseded", reason: "The PR has a newer commit." }, verdicts);
  }
  // The base may have moved while waiting, & a PR that conflicts with it can't merge as it was reviewed.
  const mergeable = await settle(
    { now: Date.now, sleep: Bun.sleep, readMergeable: () => readMergeable(ctx), log },
    { intervalMs: 10_000, limitMs: mergeableLimitMs },
  );
  decision = refuseConflicts(decision, mergeable);
  if (!decision.approve) return finish(decision, verdicts);
  const reviews = await ctx.octokit.paginate(ctx.octokit.rest.pulls.listReviews, {
    owner,
    repo: name,
    pull_number: opts.pr,
    per_page: 100,
  });
  if (reviews.some((_) => _.user?.login === approver && _.state === "APPROVED" && _.commit_id === head)) {
    log(`${approver} has already approved ${head.slice(0, 8)}.`);
    return finish(decision, verdicts);
  }
  if (opts.dryRun) log("Dry run, so not approving.");
  else {
    await ctx.octokit.rest.pulls.createReview({
      owner,
      repo: name,
      pull_number: opts.pr,
      commit_id: head,
      event: "APPROVE",
      body: approvalBody(verdicts),
    });
    log("Approved.");
  }
  return finish(decision, verdicts);
}

async function finish(decision: Decision, verdicts: Verdict[], threads: Thread[] = []) {
  log(`${decision.result}: ${decision.reason}`);
  const lines = [
    `### Auto approve: ${decision.result}`,
    "",
    decision.reason,
    "",
    ...verdicts.map((_) => `- ${_.reviewer}: ${_.status} (${_.note})`),
    ...threads.map((_) => `- open thread: ${_.path}${_.line ? `:${_.line}` : ""} ${_.comments[0]?.url ?? ""}`),
  ];
  const out = Bun.env["GITHUB_STEP_SUMMARY"];
  if (out) await appendFile(out, `${lines.join("\n")}\n`);
  return decision;
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description:
      "Approves a pull request once Claude, Copilot & Codex have all reviewed it, are happy & no review thread is open.",
  })
    .extend(help(), schema())
    .flags({
      repo: {
        type: "string",
        env: { name: "GITHUB_REPOSITORY" },
        description: "The repository, eg: owner/name. Defaults to the current directory's.",
      },
      pr: { type: "number", required: true, description: "The pull request number." },
      "run-id": {
        type: "number",
        env: { name: "GITHUB_RUN_ID" },
        description: "The workflow run whose `review` job asked for the reviews. Without it every review counts.",
      },
      approver: {
        type: "string",
        default: "github-actions[bot]",
        description: "The login the approval is made as, so an approval of the head commit is not repeated.",
      },
      interval: { type: "number", default: 30, description: "Seconds between looks at the PR." },
      "max-wait": { type: "number", default: 900, description: "Seconds to wait for the reviews at most." },
      "start-grace": {
        type: "number",
        default: startGrace / 1000,
        description:
          "Seconds Copilot's run or Codex's 👀 reaction has to appear before that reviewer is taken to be absent.",
      },
      "dry-run": { type: "boolean", default: false, description: "Say what would happen, without approving." },
    })
    .action(async ({ flags }) => {
      await autoApprove({
        repo: flags.repo,
        pr: flags.pr,
        runId: flags["run-id"],
        approver: flags.approver,
        intervalSeconds: flags.interval,
        maxWaitSeconds: flags["max-wait"],
        startGraceSeconds: flags["start-grace"],
        dryRun: flags["dry-run"],
      });
    })
    .execute();
}
