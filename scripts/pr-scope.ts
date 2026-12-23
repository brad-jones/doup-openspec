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

// Both the old & the new path of a rename count, as moving a file out of docs changes what the tests see.
export function parseNameStatus(output: string): string[] {
  // `git diff --name-status -z` gives the status, then one path (or two, for a rename or copy), each NUL terminated.
  const fields = output.split("\0").filter((_) => _ !== "");
  const paths: string[] = [];
  for (let i = 0; i < fields.length;) {
    const status = fields[i++]!;
    const count = /^[RC]/.test(status) ? 2 : 1;
    paths.push(...fields.slice(i, i + count));
    i += count;
  }
  return paths;
}

// Reports the scope, & writes it to GITHUB_OUTPUT & the step summary when run in a workflow.
async function report(result: Scope, reason: string): Promise<Scope> {
  console.log(`scope=${result} (${reason})`);
  if (Bun.env["GITHUB_OUTPUT"]) await appendFile(Bun.env["GITHUB_OUTPUT"], `scope=${result}\n`);
  if (Bun.env["GITHUB_STEP_SUMMARY"]) {
    await appendFile(Bun.env["GITHUB_STEP_SUMMARY"], `### PR scope: \`${result}\`\n\n${reason}.\n`);
  }
  return result;
}

function reasonFor(result: Scope, paths: string[]): string {
  return result === "docs"
    ? `all ${paths.length} paths are docs`
    : `${paths.find((_) => !isDocs(_)) ?? "no files"} is not docs`;
}

// The scope of a pull request, from the files it changes as GitHub lists them.
export async function prScope(opts: { repo?: string; pr: number }): Promise<Scope> {
  const repo = opts.repo || (await $`gh repo view --json nameWithOwner --jq .nameWithOwner`.text()).trim();
  const { owner, name } = parseRepo(repo);
  const token = Bun.env["GITHUB_TOKEN"] || (await $`gh auth token`.text()).trim();
  const octokit = new Octokit({ auth: token });

  const files = await octokit.paginate(octokit.rest.pulls.listFiles, {
    owner,
    repo: name,
    pull_number: opts.pr,
    per_page: 100,
  });
  const paths = files.flatMap((_) => (_.previous_filename ? [_.filename, _.previous_filename] : [_.filename]));

  if (files.length >= apiFileLimit) return report("code", `${files.length} files is more than the API lists`);
  const result = scope(paths);
  return report(result, reasonFor(result, paths));
}

// The paths the commits from `base` to `head` change, in a local checkout holding both. Only what `head` changes since
// its merge base with `base` counts (`base...head`), not what `base` has gained since, so a pull request that is behind
// its base is scoped by its own changes, as the checks test them rebased onto it.
export async function gitChangedPaths(opts: { base: string; head: string; cwd?: string }): Promise<string[]> {
  const output = await $`git diff --name-status -z -M ${`${opts.base}...${opts.head}`}`.cwd(opts.cwd ?? ".").text();
  return parseNameStatus(output);
}

// The scope of the commits from `base` to `head`, from a local checkout holding both.
export async function gitScope(opts: { base: string; head: string; cwd?: string }): Promise<Scope> {
  const paths = await gitChangedPaths(opts);
  const result = scope(paths);
  return report(result, reasonFor(result, paths));
}

if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Works out whether a pull request is docs-only (`docs`) or changes code (`code`), either from the " +
      "pull request (`--pr`) or from its commits in the local checkout (`--base` & `--head`).",
  })
    .extend(help(), schema())
    .flags({
      repo: {
        type: "string",
        env: { name: "GITHUB_REPOSITORY" },
        description: "The repository, eg: owner/name. Defaults to the current directory's. Only used with --pr.",
      },
      pr: { type: "number", description: "The pull request number, to read its files from GitHub." },
      base: { type: "string", description: "The base commit, to diff the local checkout from. Needs --head." },
      head: { type: "string", description: "The head commit, to diff the local checkout to. Needs --base." },
    })
    .action(async ({ flags }) => {
      if (flags.base && flags.head && flags.pr === undefined) {
        await gitScope({ base: flags.base, head: flags.head });
      } else if (flags.pr !== undefined && !flags.base && !flags.head) {
        await prScope({ repo: flags.repo, pr: flags.pr });
      } else {
        throw new Error("Give either --pr, or both --base & --head.");
      }
    })
    .execute();
}
