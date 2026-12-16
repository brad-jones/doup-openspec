#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { appendFile } from "node:fs/promises";
import * as path from "node:path";
import { z } from "zod";
import { parseMarker } from "./release-prepare";

const root = path.join(import.meta.dir, "..");

const pullRequests = z.array(z.object({
  number: z.number(),
  body: z.string().nullable(),
  merged_at: z.string().nullable(),
  head: z.object({ ref: z.string() }),
  base: z.object({ ref: z.string() }),
}));
export type PullRequest = z.infer<typeof pullRequests>[number];

export type Release = { "pr-number": string; "run-id": string; version: string };

// The release a commit publishes, when it's the merge of the release PR, else undefined.
export function mergedRelease(
  prs: PullRequest[],
  releaseBranch: string,
  baseBranch: string,
): Release | undefined {
  const pr = prs.find((_) => _.merged_at && _.head.ref === releaseBranch && _.base.ref === baseBranch);
  if (!pr) return undefined;
  const marker = parseMarker(pr.body ?? "");
  if (!marker) throw new Error(`Release PR #${pr.number} has no doup-release marker in its body.`);
  return { "pr-number": pr.number.toString(), "run-id": marker.runId, version: marker.version };
}

export async function releaseContext(repo: string, sha: string, releaseBranch: string, baseBranch: string) {
  // The API needs the full sha of a commit it knows, so resolve refs like HEAD first.
  const commit = (await $`git rev-parse ${sha}`.cwd(root).text()).trim();
  const prs = pullRequests.parse(await $`gh api ${`repos/${repo}/commits/${commit}/pulls`}`.json());

  // convco needs the release tags, so the checkout must have fetch-depth: 0.
  const release = mergedRelease(prs, releaseBranch, baseBranch);
  const outputs: Record<string, string> = {
    current: (await $`convco version`.cwd(root).text()).trim(),
    next: (await $`convco version --bump`.cwd(root).text()).trim(),
    release: release ? "true" : "false",
    ...release,
  };

  for (const [key, value] of Object.entries(outputs)) console.log(`${key}=${value}`);
  const out = Bun.env["GITHUB_OUTPUT"];
  if (out) await appendFile(out, Object.entries(outputs).map(([k, v]) => `${k}=${v}\n`).join(""));
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Works out the current & next versions, & whether a commit is the merge of a release PR.",
  })
    .extend(help(), schema())
    .flags({
      repo: {
        type: "string",
        required: true,
        env: { name: "GITHUB_REPOSITORY" },
        description: "The repository, eg: owner/name.",
      },
      "release-branch": {
        type: "string",
        default: "release/next",
        description: "The head branch of the release PR.",
      },
      "base-branch": {
        type: "string",
        default: "master",
        description: "The base branch of the release PR.",
      },
    })
    .args({
      name: "sha",
      description: "The commit to inspect, eg: $GITHUB_SHA. Results are also appended to $GITHUB_OUTPUT when it's set.",
      schema: z.string().min(1),
    })
    .action(async ({ flags, args: { sha } }) => {
      await releaseContext(flags.repo, sha, flags["release-branch"], flags["base-branch"]);
    })
    .execute();
}
