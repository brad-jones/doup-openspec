#!/usr/bin/env bun
// The merge queue, see docs/merge-queue.md &
// docs/decisions/0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md.
// Enabling auto-merge on a PR queues it. Each tick of .github/workflows/merge-queue.yaml gathers a snapshot of GitHub
// (the open PRs, master, the noticeboard's saved state & the config), & `decide` works out from that alone what to do:
// which `queue` statuses to post, whose auto-merge to turn off, what the noticeboard says & which PR to test next. So
// every decision is unit tested without a network, & a missed or repeated event can't throw the queue off.
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { appendFile } from "node:fs/promises";
import * as path from "node:path";
import { Octokit } from "octokit";
import { z } from "zod";
import { log, parseRepo } from "./codex-resolve";
import { readMergeable, settle } from "./pr-mergeable";

// --- Config -------------------------------------------------------------------------------------------------------

export const configPath = path.join(import.meta.dir, "..", ".github", "merge-queue.yaml");

export const configSchema = z.object({
  "allowed-enablers": z.array(z.string().min(1)).min(1),
  depth: z.number().int().refine((_) => _ === 1, {
    message: "a depth other than 1 is not supported yet, see docs/merge-queue.md",
  }),
  "release-timeout-minutes": z.number().positive(),
}).transform((_) => ({
  allowedEnablers: _["allowed-enablers"],
  depth: _.depth,
  releaseTimeoutMinutes: _["release-timeout-minutes"],
}));
export type Config = z.output<typeof configSchema>;

export function parseConfig(text: string): Config {
  const result = configSchema.safeParse(Bun.YAML.parse(text));
  if (!result.success) throw new Error(`Invalid .github/merge-queue.yaml:\n${z.prettifyError(result.error)}`);
  return result.data;
}

// --- State, saved on the noticeboard --------------------------------------------------------------------------------

// A lane is a base commit & the PRs tested on top of it, in order. One deep, `prs` has one entry.
const laneSchema = z.object({
  base: z.string(),
  baseTree: z.string(),
  prs: z.array(z.object({ number: z.number().int(), head: z.string(), expectedTree: z.string().optional() })).min(1),
  phase: z.enum(["testing", "passed"]),
  runId: z.number().int(),
  startedAt: z.string(),
  passedAt: z.string().optional(),
});
export type Lane = z.infer<typeof laneSchema>;

const outcomeSchema = z.object({
  at: z.string(),
  pr: z.number().int(),
  result: z.enum(["merged", "failed", "invalidated", "timed-out", "cancelled", "closed"]),
  base: z.string(),
  runId: z.number().int().optional(),
  note: z.string().optional(),
});
export type Outcome = z.infer<typeof outcomeSchema>;

// A rebuild the queue asked doup for: of which PR, at which head, on which master, & when.
const rebaseSchema = z.object({ pr: z.number().int(), head: z.string(), base: z.string(), at: z.string() });
export type Rebase = z.infer<typeof rebaseSchema>;

export const stateSchema = z.object({
  version: z.literal(1),
  lane: laneSchema.nullable(),
  history: z.array(outcomeSchema),
  rebases: z.array(rebaseSchema).default([]),
});
export type State = z.infer<typeof stateSchema>;

export const emptyState = (): State => ({ version: 1, lane: null, history: [], rebases: [] });

// How many outcomes the noticeboard keeps.
export const historyLength = 20;

// --- The snapshot `decide` works from -------------------------------------------------------------------------------

export type StatusState = "pending" | "success" | "failure" | "error";
export type QueueStatus = { state: StatusState; description: string; targetUrl?: string };
export type Mergeable = "MERGEABLE" | "CONFLICTING" | "UNKNOWN";
export type TestResult = "success" | "failure" | "cancelled" | "skipped";

export type PullRequest = {
  id: string;
  number: number;
  head: string;
  headRef: string;
  // The head's repository, eg: owner/name, or "" when a fork was deleted.
  headRepository: string;
  // Who opened it, as a REST login (a bot as `name[bot]`), or "" when the account is gone.
  author: string;
  isDraft: boolean;
  // Who enabled auto-merge, as a REST login (a bot as `name[bot]`), or null when it is off.
  autoMerge: { enabledBy: string } | null;
  reviewDecision: string | null;
  unresolvedThreads: number;
  // Its "Pull Request Checks" runs on the head, see `checksState`.
  checks: Checks;
  mergeable: Mergeable;
  mergeStateStatus: string;
  // The App's latest `queue` status on the head.
  queueStatus: QueueStatus | null;
  // Only for the release PR: how many of master's commits its head lacks.
  behindBy?: number;
};

export type Snapshot = {
  mode: "plan" | "report";
  repo: string;
  serverUrl: string;
  defaultBranch: string;
  master: { sha: string; tree: string };
  // The open PRs into the default branch.
  prs: PullRequest[];
  state: State;
  noticeboard: { number: number; url: string; body: string } | null;
  config: Config;
  now: number;
  // This tick's workflow run.
  runId: number;
  // The lane's PR, when it is no longer open.
  lanePr?: { state: "OPEN" | "CLOSED" | "MERGED"; mergeTree?: string };
  // Whether the lane's run is still going, when it is another run.
  laneRunActive?: boolean;
  // For `report`: how this run's test ended, & the tree it tested.
  report?: { result: TestResult; tree: string; conflict?: boolean };
  // The PRs carrying the will-merge label, open or closed, or null when they couldn't be read.
  labelled: number[] | null;
  // The App's login, eg: brad-jones[bot], which opens & pushes doup's PRs. Empty trusts nobody as doup.
  appLogin: string;
  // Whether a run of update.yaml (a dependency update or a rebuild) is going or waiting, or couldn't be read.
  updateBusy: boolean;
};

export type Action =
  | { type: "noticeboard"; body: string }
  | { type: "status"; pr: number; sha: string; status: QueueStatus }
  | { type: "disable-auto-merge"; pr: number; id: string; reason: string }
  | { type: "cancel-run"; runId: number; reason: string }
  | { type: "test"; pr: number; head: string; base: string }
  | { type: "dispatch"; reason: string }
  | { type: "rebase"; prs: number[]; reason: string }
  | { type: "label"; pr: number }
  | { type: "unlabel"; pr: number };

export type Decision = { state: State; actions: Action[]; notes: string[] };

// The release PR, opened by ci-cd.yaml's release-prepare job.
export const releaseBranch = "release/next";
export const statusContext = "queue";

// --- doup's pull requests -----------------------------------------------------------------------------------------

// The workflow that runs doup, both the scheduled `doup update` & the queue's rebuilds, in one concurrency group.
export const updateWorkflow = "update.yaml";
export const doupBranchPrefix = "doup/";
// How long after asking for a rebuild the queue treats it as started, as a dispatched run takes a few seconds to be
// listed. A constant, not a config key.
export const rebaseStartMinutes = 2;

// A doup PR: from a doup/ branch of this repository, opened by the App. An empty login (`--app-login ""`) makes none,
// as a deleted author's login is empty too.
export const isDoupPr = (
  pr: Pick<PullRequest, "headRef" | "headRepository" | "author">,
  repo: string,
  appLogin: string,
) => appLogin !== "" && pr.author === appLogin && pr.headRepository === repo && pr.headRef.startsWith(doupBranchPrefix);

// --- A pull request's own checks -----------------------------------------------------------------------------------

// The workflow whose runs are a PR's checks. merge-queue-events.yaml wakes the queue when it completes, by its name.
export const prChecksWorkflow = "pr-checks.yaml";

// A run as the REST API lists it.
export type WorkflowRun = { id: number; status: string | null; conclusion: string | null; updated_at: string };

// MISSING (no run yet), PENDING (a run is still going, `runIds` are those runs), or the uppercased conclusion of the run
// that finished last, eg: SUCCESS.
export type Checks = { state: string; runIds: number[] };

// One push can start two runs on the same head, & the concurrency group cancels one of them, but not always the older
// one. So any run still going means the checks are running, & once all have finished the one that finished last counts.
// A re-run reuses its run, whose `updated_at` moves to when the re-run ended, so the re-run's result counts.
export function checksState(runs: WorkflowRun[]): Checks {
  if (runs.length === 0) return { state: "MISSING", runIds: [] };
  const going = runs.filter((_) => _.status !== "completed");
  if (going.length > 0) return { state: "PENDING", runIds: going.map((_) => _.id) };
  const last = runs.reduce((a, b) => (Date.parse(b.updated_at) > Date.parse(a.updated_at) ? b : a));
  return { state: (last.conclusion ?? "unknown").toUpperCase(), runIds: [] };
}

const checksWords: Record<string, string> = {
  FAILURE: "failed",
  CANCELLED: "cancelled",
  TIMED_OUT: "timed out",
  STARTUP_FAILURE: "failed to start",
  ACTION_REQUIRED: "need approval",
};

// What a PR whose checks haven't passed waits for, or null once they have.
export function checksDescription(state: string): string | null {
  if (state === "SUCCESS") return null;
  if (state === "MISSING" || state === "PENDING") return "waiting for checks";
  return `waiting: checks ${checksWords[state] ?? state.toLowerCase().replaceAll("_", " ")}`;
}

// --- Status helpers -------------------------------------------------------------------------------------------------

// GitHub caps a status's description at 140 characters.
export const maxDescription = 140;

export const short = (sha: string) => sha.slice(0, 7);

export function ordinal(n: number): string {
  const teen = n % 100 >= 11 && n % 100 <= 13;
  const suffix = teen ? "th" : ({ 1: "st", 2: "nd", 3: "rd" } as Record<number, string>)[n % 10] ?? "th";
  return `${n}${suffix}`;
}

export function clampDescription(text: string): string {
  return text.length <= maxDescription ? text : `${text.slice(0, maxDescription - 1)}…`;
}

export function status(state: StatusState, description: string, targetUrl?: string): QueueStatus {
  return { state, description: clampDescription(description), ...(targetUrl ? { targetUrl } : {}) };
}

// The state & description are compared, & the link too when it points at a run, so a PR tested again on the same
// master links to its new run. A waiting status isn't reposted just to change its link.
export function sameStatus(current: QueueStatus | null, wanted: QueueStatus): boolean {
  if (current === null || current.state !== wanted.state || current.description !== wanted.description) return false;
  return !wanted.targetUrl?.includes("/actions/runs/") || current.targetUrl === wanted.targetUrl;
}

export function placeDescription(place: number, ahead: number | undefined): string {
  return place === 1 || ahead === undefined ? "next in the queue" : `${ordinal(place)} in the queue, behind #${ahead}`;
}

// Whose `UNKNOWN` mergeable is worth settling: a queued PR, which may be tested, & one whose checks are still going,
// which a conflict cancels. The release PR is neither tested nor cancelled.
export const needsSettling = (pr: PullRequest, repo: string, config: Config) =>
  pr.mergeable === "UNKNOWN" && !isRelease(pr, repo) && (isQueued(pr, config) || pr.checks.state === "PENDING");

// --- Who may be tested ----------------------------------------------------------------------------------------------

export const isRelease = (pr: PullRequest, repo: string) => pr.headRef === releaseBranch && pr.headRepository === repo;

// Queued: auto-merge enabled by an allowed login.
export const isQueued = (pr: PullRequest, config: Config) =>
  pr.autoMerge !== null && config.allowedEnablers.includes(pr.autoMerge.enabledBy);

// What a PR waits for, as its `queue` status, or null when it is ready to be tested.
export function waitingFor(pr: PullRequest, repo: string, branch: string, config: Config): QueueStatus | null {
  if (pr.headRepository !== repo) return status("failure", "pull requests from forks aren't accepted");
  // Before anything about auto-merge, so a PR whose checks the queue cancelled says why, queued or not.
  if (pr.mergeable === "CONFLICTING") return status("pending", `conflicts with ${branch}, rebase`);
  if (!pr.autoMerge) return status("pending", "waiting: auto-merge not enabled");
  if (!isQueued(pr, config)) {
    return status("pending", `waiting: auto-merge enabled by @${pr.autoMerge.enabledBy}, not allowed`);
  }
  if (pr.isDraft) return status("pending", "waiting: draft");
  if (pr.reviewDecision !== "APPROVED") return status("pending", "waiting for approval");
  if (pr.unresolvedThreads > 0) {
    return status(
      "pending",
      `waiting: ${pr.unresolvedThreads} unresolved thread${pr.unresolvedThreads > 1 ? "s" : ""}`,
    );
  }
  const checks = checksDescription(pr.checks.state);
  if (checks) return status("pending", checks);
  if (pr.mergeable !== "MERGEABLE") return status("pending", "waiting: GitHub is checking for conflicts");
  return null;
}

// --- The will-merge label ------------------------------------------------------------------------------------------

// Cosmetic & output only: it never queues or unqueues anything, see docs/merge-queue.md.
export const willMergeLabel = {
  name: "will-merge",
  color: "0e8a16",
  description: "On its way to merging through the merge queue. Set & cleared by the queue",
};

// Checks that need nobody: passed, or still running. MISSING means no run on the head, eg: a PR retargeted onto master,
// which needs someone to push or re-run, & so does any other conclusion.
const goodChecks = new Set(["SUCCESS", "PENDING"]);

// Whether a PR carries the will-merge label: queued & on its way to merging with nobody acting, once its tests pass.
export const wantsLabel = (pr: PullRequest, repo: string, config: Config) =>
  isQueued(pr, config) &&
  !isRelease(pr, repo) &&
  pr.headRepository === repo &&
  !pr.isDraft &&
  pr.reviewDecision === "APPROVED" &&
  pr.unresolvedThreads === 0 &&
  pr.mergeable !== "CONFLICTING" &&
  goodChecks.has(pr.checks.state);

// --- The decision ---------------------------------------------------------------------------------------------------

export function decide(s: Snapshot): Decision {
  const actions: Action[] = [];
  const notes: string[] = [];
  const at = new Date(s.now).toISOString();
  const history = [...s.state.history];
  const runUrl = (id: number) => `${s.serverUrl}/${s.repo}/actions/runs/${id}`;
  const onMaster = (sha: string) => `${s.defaultBranch}@${short(sha)}`;
  const byNumber = new Map(s.prs.map((_) => [_.number, _]));
  // Statuses decided while resolving the lane, which the PR's place in the queue mustn't overwrite.
  const decided = new Map<number, QueueStatus>();

  const record = (outcome: Omit<Outcome, "at">) => {
    history.unshift({ at, ...outcome });
    notes.push(`#${outcome.pr} ${outcome.result}${outcome.note ? `: ${outcome.note}` : ""}`);
  };
  // A failure posts `failure` & turns auto-merge off, so the same head isn't picked straight back up.
  const fail = (pr: PullRequest, description: string, runId: number) => {
    decided.set(pr.number, status("failure", description, runUrl(runId)));
    if (pr.autoMerge) actions.push({ type: "disable-auto-merge", pr: pr.number, id: pr.id, reason: description });
  };

  // 1. Resolve the lane: has its test ended, has its PR merged, is its result still good?
  let lane: Lane | null = s.state.lane ? structuredClone(s.state.lane) : null;
  if (lane) {
    const entry = lane.prs[0]!;
    const pr = byNumber.get(entry.number);
    const about = { pr: entry.number, base: lane.base, runId: lane.runId };
    const changed = !pr
      ? "it was closed"
      : pr.head !== entry.head
      ? "it was pushed to"
      : !isQueued(pr, s.config)
      ? "its auto-merge was turned off"
      : s.master.sha !== lane.base
      ? `${s.defaultBranch} moved`
      : undefined;

    if (lane.phase === "testing") {
      if (s.mode === "report" && s.report && lane.runId === s.runId) {
        if (!pr) {
          record({ ...about, result: "closed", note: "closed while being tested" });
          lane = null;
        } else if (changed) {
          // Not reported as passed (or failed): a later tick tests it again if it is still ready.
          record({ ...about, result: "invalidated", note: `${changed} while being tested` });
          lane = null;
        } else if (s.report.result === "success") {
          lane = { ...lane, phase: "passed", passedAt: at, prs: [{ ...entry, expectedTree: s.report.tree }] };
          notes.push(`#${entry.number} passed on ${onMaster(lane.base)}`);
        } else if (s.report.result === "failure") {
          // checks.yaml says when its rebase conflicted, which GitHub's own 3-way merge check can miss.
          const conflict = s.report.conflict === true || pr.mergeable === "CONFLICTING";
          const description = conflict
            ? `conflicts with ${s.defaultBranch}, rebase`
            : `failed on ${onMaster(lane.base)}`;
          fail(pr, description, lane.runId);
          record({ ...about, result: "failed", note: description });
          lane = null;
        } else {
          record({ ...about, result: "cancelled", note: `the test was ${s.report.result}` });
          lane = null;
        }
      } else if (!s.laneRunActive) {
        // Its run ended without reporting (cancelled, or gone), so it is tested again if it is still ready.
        record({ ...about, result: "cancelled", note: "its run ended without reporting" });
        lane = null;
      }
    } else if (!pr) {
      if (s.lanePr?.state === "MERGED") {
        const expected = entry.expectedTree;
        const mismatch = expected && s.lanePr.mergeTree && s.lanePr.mergeTree !== expected;
        record({
          ...about,
          result: "merged",
          ...(mismatch ? { note: "merged a different tree than was tested" } : {}),
        });
      } else {
        record({ ...about, result: "closed", note: "closed after passing" });
      }
      lane = null;
    } else if (changed) {
      // A pass only counts on the master it was tested on, & for the head & auto-merge it was tested with.
      record({ ...about, result: "invalidated", note: `${changed} after it passed` });
      lane = null;
    } else if (s.now - Date.parse(lane.passedAt ?? lane.startedAt) > s.config.releaseTimeoutMinutes * 60_000) {
      const description = `passed but didn't merge: ${pr.mergeStateStatus.toLowerCase().replaceAll("_", " ")}`;
      fail(pr, description, lane.runId);
      record({ ...about, result: "timed-out", note: description });
      lane = null;
    }
  }

  // A PR whose auto-merge this decision turns off is no longer queued.
  const unqueuing = new Set(actions.flatMap((_) => _.type === "disable-auto-merge" ? [_.pr] : []));

  // 2. Work out who is ready, & what everyone else waits for.
  const candidates = s.prs.filter((_) => !isRelease(_, s.repo)).sort((a, b) => a.number - b.number);
  const waiting = new Map<number, QueueStatus>();
  const ready: PullRequest[] = [];
  for (const pr of candidates) {
    if (decided.has(pr.number)) continue;
    const reason = waitingFor(pr, s.repo, s.defaultBranch, s.config);
    if (reason) waiting.set(pr.number, reason);
    else ready.push(pr);
  }

  // 3. The lane keeps its place. Only `plan` starts a test, as `report` runs after this run's test.
  const inLane = new Set(lane?.prs.map((_) => _.number) ?? []);
  const behind = ready.filter((_) => !inLane.has(_.number));
  if (!lane && s.mode === "plan" && behind.length > 0) {
    const next = behind.shift()!;
    lane = {
      base: s.master.sha,
      baseTree: s.master.tree,
      prs: [{ number: next.number, head: next.head }],
      phase: "testing",
      runId: s.runId,
      startedAt: at,
    };
    inLane.add(next.number);
    actions.push({ type: "test", pr: next.number, head: next.head, base: s.master.sha });
    notes.push(`testing #${next.number} on ${onMaster(s.master.sha)}`);
  }
  const order = [...inLane, ...behind.map((_) => _.number)];

  // 4. doup rebuilds its own queued PRs that conflict, one ask per PR, head & master, & only when no run of update.yaml
  // is going or waiting, nor was asked for moments ago, as GitHub cancels a waiting run when another one queues.
  const fresh = (r: Rebase) => s.now - Date.parse(r.at) < rebaseStartMinutes * 60_000;
  // An ask is kept while its PR & master are as they were, & any ask younger than rebaseStartMinutes is kept whatever
  // moved, so a later tick still sees that a run may be about to start. A PR whose fresh ask was made on an older master
  // counts as asked until that ask is stale, & is then asked for again on the new one.
  const kept = s.state.rebases.filter((r) => {
    const pr = byNumber.get(r.pr);
    return fresh(r) || (pr !== undefined && pr.head === r.head && r.base === s.master.sha);
  });
  const asked = new Map(kept.map((_) => [_.pr, _]));
  const due = candidates.filter((_) =>
    isQueued(_, s.config) && !unqueuing.has(_.number) && _.mergeable === "CONFLICTING" &&
    isDoupPr(_, s.repo, s.appLogin)
  );
  const idle = !s.updateBusy && !s.state.rebases.some(fresh);
  const asks: Rebase[] = idle
    ? due.filter((_) => !asked.has(_.number)).map((_) => ({ pr: _.number, head: _.head, base: s.master.sha, at }))
    : [];
  // Due & not asked yet, or asked & its run may still be going. One asked for whose run is over still conflicts, so it
  // asks for a rebase like any other PR.
  const rebuilding = new Set(
    due.filter((_) => {
      const r = asked.get(_.number);
      return !r || s.updateBusy || fresh(r);
    }).map((_) => _.number),
  );

  // 5. Every open PR's status says where it stands.
  const board = s.noticeboard?.url;
  const wanted = new Map<number, QueueStatus>();
  for (const pr of s.prs) {
    let want: QueueStatus;
    if (isRelease(pr, s.repo)) {
      want = pr.behindBy === 0
        ? status("success", `built from ${onMaster(s.master.sha)}`, board)
        : status("pending", "waiting for release-prepare to rebuild", board);
    } else if (decided.has(pr.number)) {
      want = decided.get(pr.number)!;
    } else if (lane && inLane.has(pr.number)) {
      want = lane.phase === "testing"
        ? status("pending", `testing against ${onMaster(lane.base)}`, runUrl(lane.runId))
        : status("success", `passed on ${onMaster(lane.base)}`, runUrl(lane.runId));
    } else if (order.includes(pr.number)) {
      const place = order.indexOf(pr.number) + 1;
      want = status("pending", placeDescription(place, order[place - 2]), board);
    } else if (rebuilding.has(pr.number)) {
      want = status("pending", `conflicts with ${s.defaultBranch}, doup is rebuilding it`, board);
    } else {
      want = { ...waiting.get(pr.number)!, ...(board ? { targetUrl: board } : {}) };
      // A failure stays until a maintainer queues the PR again, or a push gives it a new head.
      if (pr.queueStatus?.state === "failure" && want.state === "pending" && !isQueued(pr, s.config)) continue;
    }
    wanted.set(pr.number, want);
    if (!sameStatus(pr.queueStatus, want)) actions.push({ type: "status", pr: pr.number, sha: pr.head, status: want });
  }

  // 6. A PR whose checks are still going but that now conflicts with master can't merge as it is, so its checks &
  // reviews stop. Its status, posted above, says why: a run cancelled from outside carries no message. Only PR runs are
  // cancelled here, never the queue's own test, which fails on its own when its rebase conflicts.
  for (const pr of s.prs) {
    if (isRelease(pr, s.repo) || pr.checks.state !== "PENDING" || pr.mergeable !== "CONFLICTING") continue;
    for (const runId of pr.checks.runIds) {
      actions.push({ type: "cancel-run", runId, reason: `#${pr.number} conflicts with ${s.defaultBranch}` });
    }
  }
  if (asks.length > 0) {
    const list = asks.map((_) => `#${_.pr}`).join(", ");
    actions.push({ type: "rebase", prs: asks.map((_) => _.pr), reason: `${list} conflicts with ${s.defaultBranch}` });
    notes.push(`asking doup to rebuild ${list}`);
  }

  // 7. The noticeboard shows the lane, the queue in order & the recent outcomes, & saves the state.
  const state: State = { version: 1, lane, history: history.slice(0, historyLength), rebases: [...kept, ...asks] };
  const queued = candidates.filter((_) => !inLane.has(_.number) && isQueued(_, s.config));
  const queue: QueueEntry[] = [
    ...behind.map((_) => ({
      number: _.number,
      place: order.indexOf(_.number) + 1,
      description: wanted.get(_.number)!.description,
    })),
    ...queued.filter((_) => !order.includes(_.number)).map((_) => ({
      number: _.number,
      description: (wanted.get(_.number) ?? _.queueStatus ?? waiting.get(_.number)!).description,
    })),
  ];
  const body = renderNoticeboard({
    repo: s.repo,
    serverUrl: s.serverUrl,
    defaultBranch: s.defaultBranch,
    state,
    queue,
  });
  if (!s.noticeboard || normalise(s.noticeboard.body) !== normalise(body)) {
    actions.unshift({ type: "noticeboard", body });
  }

  // 8. `report` ends a tick that tested something, so it wakes the next one when there is more to test.
  if (s.mode === "report" && !lane && ready.length > 0) {
    actions.push({ type: "dispatch", reason: `#${ready[0]!.number} is ready to be tested` });
  }

  // 9. The will-merge label, last, as it is only cosmetic. A PR whose auto-merge this decision turns off is no longer
  // queued. Unknown labels change nothing, rather than re-adding or removing them blind.
  if (s.labelled) {
    const wanted = new Set(
      s.prs.filter((_) => !unqueuing.has(_.number) && wantsLabel(_, s.repo, s.config)).map((_) => _.number),
    );
    const has = new Set(s.labelled);
    const byNum = (a: number, b: number) => a - b;
    for (const pr of [...wanted].sort(byNum)) if (!has.has(pr)) actions.push({ type: "label", pr });
    for (const pr of [...has].sort(byNum)) if (!wanted.has(pr)) actions.push({ type: "unlabel", pr });
  }
  return { state, actions, notes };
}

// On a push to a PR: turn its auto-merge off & stop its test, then wake the queue to update its status. doup's own push
// to its own PR (a rebuild) leaves auto-merge on, see ADR-0062: its new head still needs its checks, the `approve`
// job's approval & a queue test, but no maintainer to queue it again.
export function decideUnqueue(
  pr: Pick<PullRequest, "number" | "id" | "autoMerge" | "headRef" | "headRepository" | "author">,
  state: State,
  push: { pusher: string; repo: string; appLogin: string },
): Action[] {
  const actions: Action[] = [];
  const doups = push.pusher === push.appLogin && isDoupPr(pr, push.repo, push.appLogin);
  if (pr.autoMerge && !doups) {
    actions.push({ type: "disable-auto-merge", pr: pr.number, id: pr.id, reason: "pushed to while queued" });
  }
  const lane = state.lane;
  if (lane?.phase === "testing" && lane.prs.some((_) => _.number === pr.number)) {
    actions.push({ type: "cancel-run", runId: lane.runId, reason: `#${pr.number} was pushed to while being tested` });
  }
  actions.push({ type: "dispatch", reason: `#${pr.number} was pushed to` });
  return actions;
}

// --- The noticeboard ------------------------------------------------------------------------------------------------

export const noticeboardTitle = "🚦 Merge queue";
export const noticeboardLabel = "merge-queue";
const stateMarker = "merge-queue-state";

export type QueueEntry = { number: number; place?: number; description: string };

const cell = (text: string) => text.replaceAll("|", "\\|").replaceAll("\n", " ");
const normalise = (body: string) => body.replaceAll("\r\n", "\n").trim();

// `<` & `>` are escaped so nothing in the JSON can end the HTML comment it is hidden in.
export function serialiseState(state: State): string {
  return JSON.stringify(state).replaceAll("<", "\\u003c").replaceAll(">", "\\u003e");
}

export function renderNoticeboard(v: {
  repo: string;
  serverUrl: string;
  defaultBranch: string;
  state: State;
  queue: QueueEntry[];
}): string {
  const run = (id: number | undefined) => id ? `[${id}](${v.serverUrl}/${v.repo}/actions/runs/${id})` : "";
  const sha = (x: string) => `\`${short(x)}\``;
  const lines = [
    `The merge queue's noticeboard, rewritten by every tick of the queue, so edits made here don't last. See [docs/merge-queue.md](${v.serverUrl}/${v.repo}/blob/${v.defaultBranch}/docs/merge-queue.md).`,
    "",
    "### Being tested",
    "",
  ];
  const lane = v.state.lane;
  if (lane) {
    lines.push("| PR | Base | Phase | Since | Run |", "| -- | ---- | ----- | ----- | --- |");
    for (const pr of lane.prs) {
      const since = lane.phase === "passed" ? lane.passedAt ?? lane.startedAt : lane.startedAt;
      lines.push(`| #${pr.number} | ${sha(lane.base)} | ${lane.phase} | ${since} | ${run(lane.runId)} |`);
    }
  } else {
    lines.push("Nothing is being tested.");
  }
  lines.push("", "### Queue", "");
  if (v.queue.length > 0) {
    lines.push("| Place | PR | Status |", "| ----- | -- | ------ |");
    for (const q of v.queue) {
      lines.push(`| ${q.place ? ordinal(q.place) : "-"} | #${q.number} | ${cell(q.description)} |`);
    }
  } else {
    lines.push("No other pull request is queued.");
  }
  lines.push("", "### Recent outcomes", "");
  if (v.state.history.length > 0) {
    lines.push("| When | PR | Outcome | Base | Run | Note |", "| ---- | -- | ------- | ---- | --- | ---- |");
    for (const o of v.state.history) {
      lines.push(`| ${o.at} | #${o.pr} | ${o.result} | ${sha(o.base)} | ${run(o.runId)} | ${cell(o.note ?? "")} |`);
    }
  } else {
    lines.push("None yet.");
  }
  lines.push("", `<!-- ${stateMarker} ${serialiseState(v.state)} -->`, "");
  return lines.join("\n");
}

// The saved state, or an empty one when the comment is missing or isn't valid. Starting empty is always safe: a pass
// the queue can no longer vouch for goes back to pending & is tested again.
export function parseState(body: string | null | undefined): State {
  const json = new RegExp(`<!-- ${stateMarker} (.*?) -->`, "s").exec(body ?? "")?.[1];
  if (!json) return emptyState();
  try {
    const result = stateSchema.safeParse(JSON.parse(json));
    return result.success ? result.data : emptyState();
  } catch {
    return emptyState();
  }
}

// --- GitHub ---------------------------------------------------------------------------------------------------------

type Ctx = {
  // The App's token: statuses, auto-merge, the noticeboard & every read.
  app: Octokit;
  // The run's own token, for dispatching & cancelling runs.
  actionsToken: string;
  owner: string;
  name: string;
  repo: string;
  serverUrl: string;
  appLogin: string;
  runId: number;
  dryRun: boolean;
};

export type CommonOptions = { repo?: string; runId: number; appLogin: string; config: string; dryRun: boolean };

async function connect(opts: CommonOptions): Promise<Ctx> {
  const repo = opts.repo || (await $`gh repo view --json nameWithOwner --jq .nameWithOwner`.text()).trim();
  const { owner, name } = parseRepo(repo);
  const fallback = async () => Bun.env["GITHUB_TOKEN"] || (await $`gh auth token`.text()).trim();
  const appToken = Bun.env["QUEUE_APP_TOKEN"] || await fallback();
  return {
    app: new Octokit({ auth: appToken }),
    actionsToken: await fallback(),
    owner,
    name,
    repo,
    serverUrl: Bun.env["GITHUB_SERVER_URL"] || "https://github.com",
    appLogin: opts.appLogin,
    runId: opts.runId,
    dryRun: opts.dryRun,
  };
}

// GraphQL names a bot `name`, where REST & the config name it `name[bot]`.
const restLogin = (actor: { __typename: string; login: string } | null) =>
  actor ? (actor.__typename === "Bot" ? `${actor.login}[bot]` : actor.login) : "";

const prsQuery = `
  query($owner: String!, $name: String!, $base: String!, $cursor: String) {
    repository(owner: $owner, name: $name) {
      pullRequests(states: OPEN, baseRefName: $base, first: 25, after: $cursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id number isDraft headRefName headRefOid mergeable mergeStateStatus reviewDecision
          headRepository { nameWithOwner }
          author { __typename login }
          autoMergeRequest { enabledBy { __typename login } }
          reviewThreads(first: 100) { nodes { isResolved } }
        }
      }
    }
  }`;

type PrNode = {
  id: string;
  number: number;
  isDraft: boolean;
  headRefName: string;
  headRefOid: string;
  mergeable: Mergeable;
  mergeStateStatus: string;
  reviewDecision: string | null;
  headRepository: { nameWithOwner: string } | null;
  author: { __typename: string; login: string } | null;
  autoMergeRequest: { enabledBy: { __typename: string; login: string } | null } | null;
  reviewThreads: { nodes: { isResolved: boolean }[] };
};

// Every PR's "Pull Request Checks" runs, by head. Read with the run's own token, which `plan` & `report` give
// `actions: write`, as the App's token has no actions permission. One page of the newest runs covers most heads, & a
// head with none on it is asked for on its own, so a quiet PR is never mistaken for one without checks.
async function readChecksRuns(ctx: Ctx, heads: string[]): Promise<Map<string, WorkflowRun[]>> {
  const actions = new Octokit({ auth: ctx.actionsToken });
  const query = {
    owner: ctx.owner,
    repo: ctx.name,
    workflow_id: prChecksWorkflow,
    event: "pull_request",
    per_page: 100,
  };
  const byHead = new Map<string, WorkflowRun[]>();
  const add = (runs: (WorkflowRun & { head_sha: string })[]) => {
    for (const r of runs) {
      const list = byHead.get(r.head_sha) ?? [];
      if (!list.some((_) => _.id === r.id)) {
        list.push({ id: r.id, status: r.status, conclusion: r.conclusion, updated_at: r.updated_at });
      }
      byHead.set(r.head_sha, list);
    }
  };
  add((await actions.rest.actions.listWorkflowRuns(query)).data.workflow_runs);
  for (const head of heads.filter((_) => !byHead.has(_))) {
    add((await actions.rest.actions.listWorkflowRuns({ ...query, head_sha: head })).data.workflow_runs);
  }
  return byHead;
}

async function readQueueStatus(ctx: Ctx, sha: string): Promise<QueueStatus | null> {
  const statuses = await ctx.app.rest.repos.listCommitStatusesForRef({
    owner: ctx.owner,
    repo: ctx.name,
    ref: sha,
    per_page: 100,
  });
  // Newest first. Only the App's own statuses count, as only they satisfy the ruleset.
  const mine = statuses.data.find((_) =>
    _.context === statusContext && (!ctx.appLogin || _.creator?.login === ctx.appLogin)
  );
  return mine
    ? {
      state: mine.state as StatusState,
      description: mine.description ?? "",
      ...(mine.target_url ? { targetUrl: mine.target_url } : {}),
    }
    : null;
}

async function readPullRequests(ctx: Ctx, branch: string, master: string, config: Config): Promise<PullRequest[]> {
  const nodes: PrNode[] = [];
  let cursor: string | null = null;
  for (;;) {
    const data: {
      repository: { pullRequests: { pageInfo: { hasNextPage: boolean; endCursor: string | null }; nodes: PrNode[] } };
    } = await ctx.app.graphql(prsQuery, { owner: ctx.owner, name: ctx.name, base: branch, cursor });
    nodes.push(...data.repository.pullRequests.nodes);
    if (!data.repository.pullRequests.pageInfo.hasNextPage) break;
    cursor = data.repository.pullRequests.pageInfo.endCursor;
  }

  const runs = await readChecksRuns(ctx, nodes.map((_) => _.headRefOid));
  const prs: PullRequest[] = [];
  for (const n of nodes) {
    const pr: PullRequest = {
      id: n.id,
      number: n.number,
      head: n.headRefOid,
      headRef: n.headRefName,
      headRepository: n.headRepository?.nameWithOwner ?? "",
      author: restLogin(n.author),
      isDraft: n.isDraft,
      autoMerge: n.autoMergeRequest ? { enabledBy: restLogin(n.autoMergeRequest.enabledBy) } : null,
      reviewDecision: n.reviewDecision,
      unresolvedThreads: n.reviewThreads.nodes.filter((_) => !_.isResolved).length,
      checks: checksState(runs.get(n.headRefOid) ?? []),
      mergeable: n.mergeable,
      mergeStateStatus: n.mergeStateStatus,
      queueStatus: await readQueueStatus(ctx, n.headRefOid),
    };
    if (isRelease(pr, ctx.repo)) {
      const { data } = await ctx.app.rest.repos.compareCommitsWithBasehead({
        owner: ctx.owner,
        repo: ctx.name,
        basehead: `${master}...${pr.head}`,
        per_page: 1,
      });
      pr.behindBy = data.behind_by;
    }
    prs.push(pr);
  }

  // Never acted on: an `UNKNOWN` mergeable is asked again until GitHub settles it, for a while, for every PR whose answer
  // matters, all at once, as right after master moves every PR reads `UNKNOWN`.
  await Promise.all(
    prs.filter((_) => needsSettling(_, ctx.repo, config)).map(async (pr) => {
      const settled = await settle(
        {
          now: Date.now,
          sleep: Bun.sleep,
          readMergeable: () => readMergeable({ octokit: ctx.app, owner: ctx.owner, repo: ctx.name, pr: pr.number }),
          log: (line: string) => log(`#${pr.number}: ${line}`),
        },
        { intervalMs: 5_000, limitMs: 30_000 },
      );
      pr.mergeable = settled.result === "mergeable"
        ? "MERGEABLE"
        : settled.result === "conflicting"
        ? "CONFLICTING"
        : "UNKNOWN";
    }),
  );
  return prs;
}

// The noticeboard is the open issue with the label that the App opened, so nobody else's issue can pass for it.
async function readNoticeboard(ctx: Ctx) {
  const issues = await ctx.app.rest.issues.listForRepo({
    owner: ctx.owner,
    repo: ctx.name,
    labels: noticeboardLabel,
    state: "open",
    per_page: 100,
  });
  const found = issues.data
    .filter((_) => !_.pull_request && (!ctx.appLogin || _.user?.login === ctx.appLogin))
    .sort((a, b) => a.number - b.number)[0];
  return found ? { number: found.number, url: found.html_url, body: found.body ?? "" } : null;
}

async function readMaster(ctx: Ctx) {
  const data = await ctx.app.graphql<{
    repository: { defaultBranchRef: { name: string; target: { oid: string; tree: { oid: string } } } };
  }>(
    `query($owner: String!, $name: String!) {
      repository(owner: $owner, name: $name) {
        defaultBranchRef { name target { ... on Commit { oid tree { oid } } } }
      }
    }`,
    { owner: ctx.owner, name: ctx.name },
  );
  const ref = data.repository.defaultBranchRef;
  return { branch: ref.name, sha: ref.target.oid, tree: ref.target.tree.oid };
}

async function readLanePr(ctx: Ctx, number: number) {
  const data = await ctx.app.graphql<{
    repository: {
      pullRequest: { state: "OPEN" | "CLOSED" | "MERGED"; mergeCommit: { tree: { oid: string } } | null } | null;
    };
  }>(
    `query($owner: String!, $name: String!, $number: Int!) {
      repository(owner: $owner, name: $name) { pullRequest(number: $number) { state mergeCommit { tree { oid } } } }
    }`,
    { owner: ctx.owner, name: ctx.name, number },
  );
  const pr = data.repository.pullRequest;
  return pr ? { state: pr.state, ...(pr.mergeCommit ? { mergeTree: pr.mergeCommit.tree.oid } : {}) } : undefined;
}

// A run in one of these is going, or waiting to.
const activeRunStatuses = ["queued", "in_progress", "waiting", "requested", "pending"];

async function isRunActive(ctx: Ctx, runId: number): Promise<boolean> {
  const actions = new Octokit({ auth: ctx.actionsToken });
  try {
    const { data } = await actions.rest.actions.getWorkflowRun({ owner: ctx.owner, repo: ctx.name, run_id: runId });
    return activeRunStatuses.includes(data.status ?? "");
  } catch {
    return false;
  }
}

// Whether a run of update.yaml is going or waiting. The newest page is enough, as a waiting or running run is among the
// newest. A failed read counts as busy, so the queue doesn't ask for a rebuild it can't be sure won't cancel another.
async function readUpdateBusy(ctx: Ctx): Promise<boolean> {
  const actions = new Octokit({ auth: ctx.actionsToken });
  try {
    const { data } = await actions.rest.actions.listWorkflowRuns({
      owner: ctx.owner,
      repo: ctx.name,
      workflow_id: updateWorkflow,
      per_page: 20,
    });
    return data.workflow_runs.some((_) => activeRunStatuses.includes(_.status ?? ""));
  } catch (e) {
    log(`Couldn't read ${updateWorkflow}'s runs, so no rebuild is asked for: ${message(e)}`);
    return true;
  }
}

// Every PR carrying the will-merge label, open or closed, so merged & closed PRs lose it too, & any ordinary issue
// someone put it on. The list stays short, as
// the queue keeps clearing it. A failure is logged & gives null, so this tick changes no label but does all else.
async function readLabelled(ctx: Ctx): Promise<number[] | null> {
  try {
    const issues = await ctx.app.paginate(ctx.app.rest.issues.listForRepo, {
      owner: ctx.owner,
      repo: ctx.name,
      labels: willMergeLabel.name,
      state: "all",
      per_page: 100,
    });
    return issues.map((_) => _.number);
  } catch (e) {
    log(`Couldn't read the PRs with the ${willMergeLabel.name} label, so no label changes: ${message(e)}`);
    return null;
  }
}

const message = (e: unknown) => e instanceof Error ? e.message : String(e);

export async function gather(
  ctx: Ctx,
  mode: Snapshot["mode"],
  configFile: string,
  report?: Snapshot["report"],
): Promise<Snapshot> {
  const config = parseConfig(await Bun.file(configFile).text());
  const master = await readMaster(ctx);
  const noticeboard = await readNoticeboard(ctx);
  const state = parseState(noticeboard?.body);
  const prs = await readPullRequests(ctx, master.branch, master.sha, config);
  const lane = state.lane;
  const laneNumber = lane?.prs[0]?.number;
  const lanePr = laneNumber && !prs.some((_) => _.number === laneNumber)
    ? await readLanePr(ctx, laneNumber)
    : undefined;
  const laneRunActive = lane?.phase === "testing" && lane.runId !== ctx.runId
    ? await isRunActive(ctx, lane.runId)
    : undefined;
  return {
    mode,
    repo: ctx.repo,
    serverUrl: ctx.serverUrl,
    defaultBranch: master.branch,
    master: { sha: master.sha, tree: master.tree },
    prs,
    state,
    noticeboard,
    config,
    now: Date.now(),
    runId: ctx.runId,
    ...(lanePr ? { lanePr } : {}),
    ...(laneRunActive !== undefined ? { laneRunActive } : {}),
    ...(report ? { report } : {}),
    labelled: await readLabelled(ctx),
    appLogin: ctx.appLogin,
    updateBusy: await readUpdateBusy(ctx),
  };
}

export function describeAction(a: Action): string {
  switch (a.type) {
    case "noticeboard":
      return "update the noticeboard";
    case "status":
      return `#${a.pr}: ${a.status.state} "${a.status.description}"`;
    case "disable-auto-merge":
      return `#${a.pr}: turn auto-merge off (${a.reason})`;
    case "cancel-run":
      return `cancel run ${a.runId} (${a.reason})`;
    case "test":
      return `test #${a.pr} (${short(a.head)}) on ${short(a.base)}`;
    case "dispatch":
      return `dispatch the next tick (${a.reason})`;
    case "rebase":
      return `ask doup to rebuild ${a.prs.map((_) => `#${_}`).join(", ")} (${a.reason})`;
    case "label":
      return `#${a.pr}: add the ${willMergeLabel.name} label`;
    case "unlabel":
      return `#${a.pr}: remove the ${willMergeLabel.name} label`;
  }
}

async function writeNoticeboard(ctx: Ctx, noticeboard: Snapshot["noticeboard"], body: string) {
  const repo = { owner: ctx.owner, repo: ctx.name };
  if (noticeboard) {
    await ctx.app.rest.issues.update({ ...repo, issue_number: noticeboard.number, body });
    return;
  }
  try {
    await ctx.app.rest.issues.createLabel({
      ...repo,
      name: noticeboardLabel,
      color: "fbca04",
      description: "The merge queue's noticeboard",
    });
  } catch {
    // It exists already.
  }
  const { data: issue } = await ctx.app.rest.issues.create({
    ...repo,
    title: noticeboardTitle,
    body,
    labels: [noticeboardLabel],
  });
  log(`Created the noticeboard, ${issue.html_url}.`);
  // Locked so only collaborators can comment, & pinned so it's easy to find. Neither is needed for the queue to work.
  try {
    await ctx.app.rest.issues.lock({ ...repo, issue_number: issue.number });
    await ctx.app.graphql(`mutation($id: ID!) { pinIssue(input: { issueId: $id }) { issue { id } } }`, {
      id: issue.node_id,
    });
  } catch (e) {
    log(`Couldn't lock or pin the noticeboard: ${message(e)}`);
  }
}

const gh = (ctx: Ctx) => ({ ...Bun.env, GH_TOKEN: ctx.actionsToken });

// The will-merge label is created with its colour & description before it is first added, as adding a missing label
// creates it grey. Failures are only logged: the label is cosmetic, & the next tick tries again.
async function writeLabel(ctx: Ctx, a: Extract<Action, { type: "label" | "unlabel" }>, created: { done: boolean }) {
  const repo = { owner: ctx.owner, repo: ctx.name };
  try {
    if (a.type === "unlabel") {
      await ctx.app.rest.issues.removeLabel({ ...repo, issue_number: a.pr, name: willMergeLabel.name });
      return;
    }
    if (!created.done) {
      try {
        await ctx.app.rest.issues.createLabel({ ...repo, ...willMergeLabel });
      } catch (e) {
        // A 422 is "already exists". Anything else skips adding it, which would create it grey, & the next label
        // action (or tick) tries to create it again.
        if ((e as { status?: number }).status !== 422) throw e;
      }
      created.done = true;
    }
    await ctx.app.rest.issues.addLabels({ ...repo, issue_number: a.pr, labels: [willMergeLabel.name] });
  } catch (e) {
    log(`Couldn't ${a.type === "label" ? "add" : "remove"} #${a.pr}'s ${willMergeLabel.name} label: ${message(e)}`);
  }
}

export async function apply(ctx: Ctx, snapshot: Pick<Snapshot, "noticeboard" | "defaultBranch">, actions: Action[]) {
  const created = { done: false };
  for (const a of actions) {
    log(`${ctx.dryRun ? "Would " : ""}${describeAction(a)}`);
    if (ctx.dryRun) continue;
    switch (a.type) {
      case "noticeboard":
        await writeNoticeboard(ctx, snapshot.noticeboard, a.body);
        break;
      case "status":
        await ctx.app.rest.repos.createCommitStatus({
          owner: ctx.owner,
          repo: ctx.name,
          sha: a.sha,
          state: a.status.state,
          description: a.status.description,
          context: statusContext,
          ...(a.status.targetUrl ? { target_url: a.status.targetUrl } : {}),
        });
        break;
      case "disable-auto-merge":
        await ctx.app.graphql(
          `mutation($id: ID!) { disablePullRequestAutoMerge(input: { pullRequestId: $id }) { clientMutationId } }`,
          { id: a.id },
        );
        break;
      case "cancel-run": {
        // A run that has finished already can't be cancelled, which is fine.
        const run = await $`gh run cancel ${a.runId} --repo ${ctx.repo}`.env(gh(ctx)).nothrow().quiet();
        if (run.exitCode !== 0) log(`Couldn't cancel run ${a.runId}: ${run.stderr.toString().trim()}`);
        break;
      }
      case "dispatch":
        await $`gh workflow run merge-queue.yaml --repo ${ctx.repo} --ref ${snapshot.defaultBranch}`.env(gh(ctx))
          .quiet();
        break;
      case "rebase": {
        // A failure (eg: the workflow is disabled) is only logged, so the rest of the tick still happens. The ask is
        // recorded anyway, so the PR asks for a rebase until it or master moves.
        const prs = `pull-requests=${JSON.stringify(a.prs)}`;
        const run =
          await $`gh workflow run ${updateWorkflow} --repo ${ctx.repo} --ref ${snapshot.defaultBranch} -f ${prs}`
            .env(gh(ctx)).nothrow().quiet();
        if (run.exitCode !== 0) log(`Couldn't dispatch ${updateWorkflow}: ${run.stderr.toString().trim()}`);
        break;
      }
      case "test":
        // Not an API call: `plan` hands it to the `test` job through $GITHUB_OUTPUT.
        break;
      case "label":
      case "unlabel":
        await writeLabel(ctx, a, created);
        break;
    }
  }
}

async function summarise(title: string, notes: string[], actions: Action[], dryRun: boolean) {
  const lines = [
    `### Merge queue: ${title}${dryRun ? " (dry run)" : ""}`,
    "",
    ...notes.map((_) => `- ${_}`),
    ...(actions.length > 0 ? actions.map((_) => `- ${describeAction(_)}`) : ["- Nothing to do."]),
  ];
  for (const note of notes) log(note);
  const out = Bun.env["GITHUB_STEP_SUMMARY"];
  if (out) await appendFile(out, `${lines.join("\n")}\n`);
}

async function output(values: Record<string, string>) {
  for (const [key, value] of Object.entries(values)) log(`${key}=${value}`);
  const out = Bun.env["GITHUB_OUTPUT"];
  if (out) await appendFile(out, Object.entries(values).map(([k, v]) => `${k}=${v}\n`).join(""));
}

// --- The subcommands ------------------------------------------------------------------------------------------------

// Starts a tick: resolves the lane, posts every status & picks the next PR to test, if any.
export async function plan(opts: CommonOptions) {
  const ctx = await connect(opts);
  const snapshot = await gather(ctx, "plan", opts.config);
  const decision = decide(snapshot);
  await apply(ctx, snapshot, decision.actions);
  const test = decision.actions.find((_) => _.type === "test");
  await output(test ? { test: "true", pr: String(test.pr), head: test.head, base: test.base } : { test: "false" });
  await summarise("plan", decision.notes, decision.actions, opts.dryRun);
  return decision;
}

// Ends a tick that tested a PR: passes or fails it, unless what it was tested on has changed.
export async function report(opts: CommonOptions & { result: TestResult; tree: string; conflict: boolean }) {
  const ctx = await connect(opts);
  const snapshot = await gather(ctx, "report", opts.config, {
    result: opts.result,
    tree: opts.tree,
    conflict: opts.conflict,
  });
  const decision = decide(snapshot);
  await apply(ctx, snapshot, decision.actions);
  await summarise(`report (${opts.result})`, decision.notes, decision.actions, opts.dryRun);
  return decision;
}

// Only the label actions of a decision, for `labels`.
export const labelActions = (d: Pick<Decision, "actions">) =>
  d.actions.filter((_): _ is Extract<Action, { type: "label" | "unlabel" }> =>
    _.type === "label" || _.type === "unlabel"
  );

// On any PR event: brings every PR's will-merge label up to date, from the same snapshot & decision as a tick, without
// waiting behind a tick that is testing. Writes no status, noticeboard, auto-merge or run.
export async function labels(opts: CommonOptions) {
  const ctx = await connect(opts);
  const snapshot = await gather(ctx, "plan", opts.config);
  const actions = labelActions(decide(snapshot));
  await apply(ctx, snapshot, actions);
  await summarise("labels", [], actions, opts.dryRun);
  return actions;
}

// On a push to a PR: turns its auto-merge off, stops its test & wakes the queue.
export async function unqueue(opts: CommonOptions & { pr: number; pusher: string }) {
  const ctx = await connect(opts);
  type Actor = { __typename: string; login: string } | null;
  const data = await ctx.app.graphql<{
    repository: {
      pullRequest: {
        id: string;
        headRefName: string;
        headRepository: { nameWithOwner: string } | null;
        author: Actor;
        autoMergeRequest: { enabledBy: Actor } | null;
      } | null;
    };
  }>(
    `query($owner: String!, $name: String!, $number: Int!) {
      repository(owner: $owner, name: $name) {
        pullRequest(number: $number) {
          id headRefName headRepository { nameWithOwner } author { __typename login }
          autoMergeRequest { enabledBy { __typename login } }
        }
      }
    }`,
    { owner: ctx.owner, name: ctx.name, number: opts.pr },
  );
  const pr = data.repository.pullRequest;
  if (!pr) throw new Error(`${ctx.repo}#${opts.pr} doesn't exist.`);
  const noticeboard = await readNoticeboard(ctx);
  const actions = decideUnqueue(
    {
      number: opts.pr,
      id: pr.id,
      headRef: pr.headRefName,
      headRepository: pr.headRepository?.nameWithOwner ?? "",
      author: restLogin(pr.author),
      autoMerge: pr.autoMergeRequest ? { enabledBy: restLogin(pr.autoMergeRequest.enabledBy) } : null,
    },
    parseState(noticeboard?.body),
    { pusher: opts.pusher, repo: ctx.repo, appLogin: ctx.appLogin },
  );
  const { branch } = await readMaster(ctx);
  await apply(ctx, { noticeboard, defaultBranch: branch }, actions);
  await summarise(`unqueue #${opts.pr}`, [], actions, opts.dryRun);
  return actions;
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  const common = {
    repo: {
      type: "string",
      env: { name: "GITHUB_REPOSITORY" },
      description: "The repository, eg: owner/name. Defaults to the current directory's.",
    },
    "run-id": {
      type: "number",
      default: 0,
      env: { name: "GITHUB_RUN_ID" },
      description: "This tick's workflow run, recorded as the lane's run when it starts a test.",
    },
    "app-login": {
      type: "string",
      default: "brad-jones[bot]",
      description:
        "The login of the App that posts `queue` & owns the noticeboard. Statuses & issues of anyone else are ignored. Empty to trust any.",
    },
    config: { type: "string", default: configPath, description: "The queue's config file." },
    "dry-run": { type: "boolean", default: false, description: "Print the actions instead of applying them." },
  } as const;
  type Flags = { repo?: string; "run-id": number; "app-login": string; config: string; "dry-run": boolean };
  const options = (flags: Flags): CommonOptions => ({
    repo: flags.repo,
    runId: flags["run-id"],
    appLogin: flags["app-login"],
    config: flags.config,
    dryRun: flags["dry-run"],
  });

  await new Crust(import.meta.file, {
    description:
      "The merge queue: tests one queued pull request at a time on the latest master, & gates auto-merge with a `queue` status.",
  })
    .extend(help(), schema())
    .command("plan", {
      description:
        "Starts a tick: updates every PR's `queue` status & the noticeboard, & writes the PR to test (test, pr, head, base) to $GITHUB_OUTPUT.",
    }, (cmd) =>
      cmd.flags(common).action(async ({ flags }) => {
        await plan(options(flags));
      }))
    .command("report", {
      description:
        "Ends a tick that tested a PR: passes it, fails it, or drops the result if what it was tested on changed.",
    }, (cmd) =>
      cmd.flags({
        ...common,
        result: {
          type: "string",
          required: true,
          choices: ["success", "failure", "cancelled", "skipped"],
          description: "How the test job ended, ie: `needs.test.result`.",
        },
        tree: {
          type: "string",
          default: "",
          description: "The tree the test checked, ie: checks.yaml's `tree` output.",
        },
        conflict: {
          type: "boolean",
          default: false,
          description: "The PR's rebase onto master conflicted, ie: checks.yaml's `conflict` output.",
        },
      }).action(async ({ flags }) => {
        await report({
          ...options(flags),
          result: flags.result as TestResult,
          tree: flags.tree,
          conflict: flags.conflict,
        });
      }))
    .command("labels", {
      description:
        "On a PR event: adds & removes the will-merge label on every PR, as a tick would, without waiting for one.",
    }, (cmd) =>
      cmd.flags(common).action(async ({ flags }) => {
        await labels(options(flags));
      }))
    .command(
      "unqueue",
      {
        description:
          "On a push to a PR: turns its auto-merge off (unless it is doup's own push to its own PR), cancels its test if it is being tested, & dispatches a tick.",
      },
      (cmd) =>
        cmd.flags({
          ...common,
          pr: { type: "number", required: true, description: "The pull request pushed to." },
          pusher: {
            type: "string",
            required: true,
            description: "Who pushed, as a REST login, ie: the event's `sender.login`.",
          },
        })
          .action(async ({ flags }) => {
            await unqueue({ ...options(flags), pr: flags.pr, pusher: flags.pusher });
          }),
    )
    .execute();
}
