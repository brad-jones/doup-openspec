#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { appendFile } from "node:fs/promises";
import { Octokit } from "octokit";
import { log, parseRepo } from "./codex-resolve";

// GitHub's answer to "can this PR merge into its base?". It is worked out lazily: `UNKNOWN` until GitHub has worked it
// out, & asking is what prompts it to. `mergeStateStatus` isn't used, as it is also `BLOCKED` by missing approvals &
// pending checks, which are normal during a run.
export type Mergeable = "MERGEABLE" | "CONFLICTING" | "UNKNOWN";
export type MergeableRead = { mergeable: Mergeable; base: string };

// Everything the poller touches, so it can be tested without a network or a real clock.
export type Deps = {
  now: () => number;
  sleep: (ms: number) => Promise<void>;
  readMergeable: () => Promise<MergeableRead>;
  log?: (message: string) => void;
};

export type SettleResult = { result: "mergeable" | "conflicting" | "undetermined"; base: string };

// API errors & rate limits are retried, waiting twice as long after each one in a row, up to this long.
const maxBackoffMs = 5 * 60_000;
const backoff = (intervalMs: number, errors: number) => Math.min(intervalMs * 2 ** (errors - 1), maxBackoffMs);
const describe = (e: unknown) => e instanceof Error ? e.message : String(e);

// Polls until GitHub settles on `MERGEABLE` or `CONFLICTING`, or the limit runs out (`undetermined`).
export async function settle(deps: Deps, opts: { intervalMs: number; limitMs: number }): Promise<SettleResult> {
  const say = deps.log ?? (() => {});
  const deadline = deps.now() + opts.limitMs;
  let base = "";
  let errors = 0;
  for (;;) {
    let wait = opts.intervalMs;
    try {
      const read = await deps.readMergeable();
      base = read.base;
      errors = 0;
      say(`mergeable: ${read.mergeable}`);
      if (read.mergeable === "MERGEABLE") return { result: "mergeable", base };
      if (read.mergeable === "CONFLICTING") return { result: "conflicting", base };
    } catch (e) {
      wait = backoff(opts.intervalMs, ++errors);
      say(`Couldn't read mergeable, retrying in ${wait / 1000}s: ${describe(e)}`);
    }
    const left = deadline - deps.now();
    if (left <= 0) return { result: "undetermined", base };
    await deps.sleep(Math.min(wait, left));
  }
}

type Ctx = { octokit: Octokit; owner: string; repo: string; pr: number };

export async function connect(opts: { repo?: string; pr: number }): Promise<Ctx> {
  const repo = opts.repo || (await $`gh repo view --json nameWithOwner --jq .nameWithOwner`.text()).trim();
  const { owner, name } = parseRepo(repo);
  const token = Bun.env["GITHUB_TOKEN"] || (await $`gh auth token`.text()).trim();
  return { octokit: new Octokit({ auth: token }), owner, repo: name, pr: opts.pr };
}

// Reads the PR's `mergeable` once. Reused by scripts/auto-approve.ts.
export async function readMergeable(ctx: Ctx): Promise<MergeableRead> {
  const data = await ctx.octokit.graphql<
    { repository: { pullRequest: { mergeable: Mergeable; baseRefName: string } | null } }
  >(
    `query($owner: String!, $name: String!, $number: Int!) {
      repository(owner: $owner, name: $name) { pullRequest(number: $number) { mergeable baseRefName } }
    }`,
    { owner: ctx.owner, name: ctx.repo, number: ctx.pr },
  );
  const pr = data.repository.pullRequest;
  if (!pr) throw new Error(`${ctx.owner}/${ctx.repo}#${ctx.pr} doesn't exist.`);
  return { mergeable: pr.mergeable, base: pr.baseRefName };
}

const realDeps = (ctx: Ctx): Deps => ({
  now: Date.now,
  sleep: Bun.sleep,
  readMergeable: () => readMergeable(ctx),
  log,
});

// The CLI's outcomes: an annotation, a step summary & an error (so a non-zero exit) for a conflict or no answer.
async function report(pr: number, base: string, result: string) {
  const onto = base || "the base branch";
  const message = result === "conflicting"
    ? `#${pr} conflicts with \`${onto}\`. Rebase it onto \`origin/${onto}\` & push, which runs the checks again.`
    : `GitHub couldn't settle whether #${pr} can merge into \`${onto}\`, so no review was requested. Re-run the job or push again.`;
  const title = result === "conflicting" ? "Merge conflict" : "Mergeability undetermined";
  const summary = Bun.env["GITHUB_STEP_SUMMARY"];
  if (result === "conflicting" || result === "undetermined") {
    console.log(`::error title=${title}::${message.replaceAll("`", "")}`);
    if (summary) await appendFile(summary, `### ${title}\n\n${message}\n`);
    throw new Error(message.replaceAll("`", ""));
  }
  const ok = `#${pr} can merge into \`${onto}\`.`;
  log(ok.replaceAll("`", ""));
  if (summary) await appendFile(summary, `### No merge conflict\n\n${ok}\n`);
}

const sharedFlags = {
  repo: {
    type: "string",
    env: { name: "GITHUB_REPOSITORY" },
    description: "The repository, eg: owner/name. Defaults to the current directory's.",
  },
  pr: { type: "number", required: true, description: "The pull request number." },
} as const;

if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Checks whether a pull request can merge into its base, without acting on GitHub's `UNKNOWN`.",
  })
    .extend(help(), schema())
    .command("gate", {
      description:
        "Waits for GitHub to settle whether a PR can merge. Passes on mergeable, & fails on a conflict or when the timeout runs out.",
    }, (cmd) =>
      cmd
        .flags({
          ...sharedFlags,
          interval: { type: "number", default: 10, description: "Seconds between polls." },
          timeout: { type: "number", default: 300, description: "Seconds to wait for a settled answer at most." },
        })
        .action(async ({ flags }) => {
          const ctx = await connect(flags);
          const { result, base } = await settle(realDeps(ctx), {
            intervalMs: flags.interval * 1000,
            limitMs: flags.timeout * 1000,
          });
          await report(flags.pr, base, result);
        }))
    .execute();
}
