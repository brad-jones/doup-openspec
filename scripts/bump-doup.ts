#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import * as path from "node:path";

// The repo whose releases ship doup & its action, & the workflow that runs that action on this repo.
const defaultRepo = "brad-jones/doup-openspec";
const defaultWorkflow = path.join(import.meta.dir, "..", ".github", "workflows", "update.yaml");

export type Release = { tag: string; sha: string };

// The latest release's tag & the commit it points to. The commits API peels an annotated tag to its commit.
export async function latestRelease(repo: string): Promise<Release> {
  const tag = (await $`gh api repos/${repo}/releases/latest --jq .tag_name`.text()).trim();
  const sha = (await $`gh api repos/${repo}/commits/${tag} --jq .sha`.text()).trim();
  if (!/^[0-9a-f]{40}$/.test(sha)) throw new Error(`${repo}'s release ${tag} has no commit SHA (got "${sha}").`);
  return { tag, sha };
}

// Points every `uses: <repo>@<sha> # <tag>` of the action at the release, & fails when there is none to point.
export function pinAction(workflow: string, repo: string, release: Release): string {
  const escaped = repo.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const pin = new RegExp(`uses: ${escaped}@[0-9a-f]{40}(?: # \\S+)?`, "g");
  if (!pin.test(workflow)) throw new Error(`No \`uses: ${repo}@<sha>\` to bump.`);
  return workflow.replace(pin, `uses: ${repo}@${release.sha} # ${release.tag}`);
}

// Pins the workflow's action to doup's latest release. `task run:bump` re-locks the plugins after it.
export async function bumpDoup(opts: { repo: string; workflow: string }): Promise<Release> {
  const release = await latestRelease(opts.repo);
  const before = await Bun.file(opts.workflow).text();
  const after = pinAction(before, opts.repo, release);
  await Bun.write(opts.workflow, after);
  const file = path.relative(process.cwd(), opts.workflow);
  console.log(before === after ? `${file} already runs ${release.tag}` : `${file} now runs ${release.tag}`);
  return release;
}

if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Pins the doup action in the update workflow to doup's latest release, by its commit SHA.",
  })
    .extend(help(), schema())
    .flags({
      repo: { type: "string", default: defaultRepo, description: "The repo that releases doup, eg: owner/name." },
      workflow: { type: "string", default: defaultWorkflow, description: "The workflow file to bump." },
    })
    .action(async ({ flags }) => {
      await bumpDoup(flags);
    })
    .execute();
}
