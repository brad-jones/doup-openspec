#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { appendFile } from "node:fs/promises";
import { Octokit } from "octokit";
import { parseRepo } from "./codex-resolve";

// What counts as documentation, so a PR that only changes it runs no tests. Every pattern is matched against a path
// relative to the repo root.
const docsPatterns = [
  // Markdown anywhere, including the OpenSpec plans, ADRs & the agent skills & instructions.
  /\.md$/,
  // An OpenSpec change's metadata, which every plan-only PR carries beside its Markdown.
  /^openspec\/changes\/(archive\/)?[^/]+\/\.openspec\.yaml$/,
  // The license.
  /^LICENSE$/,
  // The agent harness's generated lock file.
  /^apm\.lock\.yaml$/,
];

// Markdown that is not docs, as a test reads it. Add any Markdown file a test starts reading here.
const codeExceptions = [
  // Test fixtures, under any directory.
  /(^|\/)testdata\//,
  // The OpenRPC spec's embedded documents are validated by `task openrpc:test`, see
  // projects/doup_openrpc/scripts/check.ts.
  /^projects\/doup_openrpc\/(SPEC|README)\.md$/,
];

// The GitHub API lists at most this many files of a PR.
const apiFileLimit = 3000;

export type Scope = "docs" | "code";

export function isDocs(path: string): boolean {
  return docsPatterns.some((_) => _.test(path)) && !codeExceptions.some((_) => _.test(path));
}

// `docs` when there is at least one path & every one is docs, else `code` (so no files at all is `code`).
export function scope(paths: string[]): Scope {
  return paths.length > 0 && paths.every(isDocs) ? "docs" : "code";
}

export async function prScope(opts: { repo?: string; pr: number }): Promise<Scope> {
  const repo = opts.repo || (await $`gh repo view --json nameWithOwner --jq .nameWithOwner`.text()).trim();
  const { owner, name } = parseRepo(repo);
  const token = Bun.env["GITHUB_TOKEN"] || (await $`gh auth token`.text()).trim();
  const octokit = new Octokit({ auth: token });

  // Both the old & the new path of a rename count, as moving a file out of docs changes what the tests see.
  const files = await octokit.paginate(octokit.rest.pulls.listFiles, {
    owner,
    repo: name,
    pull_number: opts.pr,
    per_page: 100,
  });
  const paths = files.flatMap((_) => (_.previous_filename ? [_.filename, _.previous_filename] : [_.filename]));

  const result: Scope = files.length >= apiFileLimit ? "code" : scope(paths);
  const reason = files.length >= apiFileLimit
    ? `${files.length} files is more than the API lists`
    : result === "docs"
    ? `all ${files.length} files are docs`
    : `${paths.find((_) => !isDocs(_)) ?? "no files"} is not docs`;
  console.log(`scope=${result} (${reason})`);

  if (Bun.env["GITHUB_OUTPUT"]) await appendFile(Bun.env["GITHUB_OUTPUT"], `scope=${result}\n`);
  if (Bun.env["GITHUB_STEP_SUMMARY"]) {
    await appendFile(Bun.env["GITHUB_STEP_SUMMARY"], `### PR scope: \`${result}\`\n\n${reason}.\n`);
  }
  return result;
}

if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Works out whether a pull request is docs-only (`docs`) or changes code (`code`).",
  })
    .extend(help(), schema())
    .flags({
      repo: {
        type: "string",
        env: { name: "GITHUB_REPOSITORY" },
        description: "The repository, eg: owner/name. Defaults to the current directory's.",
      },
      pr: { type: "number", required: true, description: "The pull request number." },
    })
    .action(async ({ flags }) => {
      await prScope({ repo: flags.repo, pr: flags.pr });
    })
    .execute();
}
