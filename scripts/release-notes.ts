#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { z } from "zod";

// Drafts the release notes of the unreleased commits with communique, configured by communique.toml, see ADR-0066.
// release-prepare.ts imports this module to draft the release PR's notes, & `task release:notes` runs it locally.

const root = path.join(import.meta.dir, "..");

// Long enough for a big release on a slow model, short enough to leave the release-prepare job time to fall back.
export const draftTimeoutMs = 20 * 60 * 1000;

// The Keep a Changelog categories, the only sections a CHANGELOG.md entry may have.
export const categories = ["Added", "Changed", "Deprecated", "Removed", "Fixed", "Security"];

// The fields of communique's `--draft` JSON we use. It holds more, eg: the release title & the coverage as data.
export const draftSchema = z.object({
  repo: z.string(),
  previous_ref: z.string(),
  release_body: z.string(),
  changelog: z.string(),
});
export type Draft = z.infer<typeof draftSchema>;

export type DraftResult = { draft: Draft; coverage: string };

export type Env = Record<string, string | undefined>;

// The token communique reads GitHub with. In CI COMMUNIQUE_GITHUB_TOKEN is the job's read only token, so the model's
// tools never hold the App token that pushes the release PR. Without any token communique would silently draft from
// git alone, so that is an error.
export async function resolveGithubToken(env: Env, ghToken: () => Promise<string>): Promise<string> {
  const token = env["COMMUNIQUE_GITHUB_TOKEN"] || env["GITHUB_TOKEN"] || (await ghToken().catch(() => "")).trim();
  if (!token) throw new Error("No GitHub token: set COMMUNIQUE_GITHUB_TOKEN or GITHUB_TOKEN, or log in with gh.");
  return token;
}

// communique's arguments. `HEAD` drafts the unreleased commits without publishing anything, & `v<last>` makes the range
// the one convco bumped the version from. With no earlier release, communique starts from the root commit.
export function communiqueArgs(o: { last: string; draftFile: string; reportFile: string; model?: string }): string[] {
  return [
    "generate",
    "HEAD",
    ...(o.last === "0.0.0" ? [] : [`v${o.last}`]),
    "--draft",
    o.draftFile,
    "--review-report",
    o.reportFile,
    "--tag-pattern",
    "v[0-9]*",
    ...(o.model ? ["--model", o.model] : []),
  ];
}

// Parses communique's draft, & checks it covers the commits since the last release & no others.
export function parseDraft(json: unknown, last: string): Draft {
  const draft = draftSchema.parse(json);
  if (last !== "0.0.0" && draft.previous_ref !== `v${last}`) {
    throw new Error(`The draft starts from ${draft.previous_ref}, not the last release v${last}.`);
  }
  return draft;
}

// Keeps the last part of a long text, which is where an error's cause usually is.
export function tail(text: string, max: number): string {
  return text.length <= max ? text : `...${text.slice(text.length - max)}`;
}

export type DraftOptions = { last: string; model?: string; timeoutMs?: number; env?: Env; cwd?: string };

// Runs communique in draft mode for HEAD, writing only to a temp dir. It throws when no draft can be had, eg: no key,
// communique failing or timing out, or a draft that doesn't parse.
export async function draftReleaseNotes(o: DraftOptions): Promise<DraftResult> {
  const env = o.env ?? Bun.env;
  const apiKey = env["OPENCODE_API_KEY"];
  if (!apiKey) throw new Error("OPENCODE_API_KEY is not set.");
  const githubToken = await resolveGithubToken(env, () => $`gh auth token`.quiet().text());

  const dir = await mkdtemp(path.join(tmpdir(), "doup-release-notes-"));
  try {
    const draftFile = path.join(dir, "draft.json");
    const reportFile = path.join(dir, "coverage.md");
    const args = communiqueArgs({ last: o.last, draftFile, reportFile, model: o.model });
    console.error(`$ communique ${args.join(" ")}`);

    // The keys are only given to communique, never to this process's other children.
    const proc = Bun.spawn(["communique", ...args], {
      cwd: o.cwd ?? root,
      env: { ...env, OPENAI_API_KEY: apiKey, GITHUB_TOKEN: githubToken },
      stdin: "ignore",
      stdout: "inherit",
      stderr: "pipe",
    });
    // SIGKILL follows if it ignores SIGTERM, so a hung communique can't hold the job until its own timeout.
    let timedOut = false;
    let killer: ReturnType<typeof setTimeout> | undefined;
    const timer = setTimeout(() => {
      timedOut = true;
      proc.kill("SIGTERM");
      killer = setTimeout(() => proc.kill("SIGKILL"), 10_000);
    }, o.timeoutMs ?? draftTimeoutMs);

    // Shows communique's progress as it runs, & keeps it for the error.
    let stderr = "";
    const decoder = new TextDecoder();
    for await (const chunk of proc.stderr) {
      process.stderr.write(chunk);
      stderr += decoder.decode(chunk, { stream: true });
    }
    const code = await proc.exited;
    clearTimeout(timer);
    clearTimeout(killer);

    if (timedOut) throw new Error(`communique timed out after ${Math.round((o.timeoutMs ?? draftTimeoutMs) / 1000)}s.`);
    if (code !== 0) throw new Error(`communique exited with ${code}: ${tail(stderr.trim(), 4000)}`);

    const draft = parseDraft(await Bun.file(draftFile).json(), o.last);
    const coverage = (await Bun.file(reportFile).exists()) ? (await Bun.file(reportFile).text()).trim() : "";
    return { draft, coverage };
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}

// Calls fn with every line of Markdown outside fenced code blocks, keeping what it returns, & the fenced lines as they are.
function outsideFences(text: string, fn: (line: string) => string): string {
  let fence: string | undefined;
  return text.split("\n").map((line) => {
    const opener = line.match(/^\s*(`{3,}|~{3,})/)?.[1];
    if (fence) {
      if (opener && opener[0] === fence[0] && opener.length >= fence.length) fence = undefined;
      return line;
    }
    if (opener) {
      fence = opener;
      return line;
    }
    return fn(line);
  }).join("\n");
}

// The text of every Markdown heading outside fenced code blocks, without the emoji or punctuation around it, so
// `## ✨ Added:` reads as `Added`.
export function headings(text: string): string[] {
  const found: string[] = [];
  outsideFences(text, (line) => {
    const match = line.match(/^#{1,6}\s+(.*)$/);
    if (match) found.push(match[1]!.replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}]+$/gu, ""));
    return line;
  });
  return found;
}

// Sets every Markdown heading of an entry's body to `###`, under the entry's `##` version heading.
export function setHeadingLevels(text: string): string {
  return outsideFences(text, (line) => line.replace(/^#{1,6}\s+/, "### "));
}

// Section names that list commits by their type rather than by what users get, which neither the notes nor the entry
// may have.
const commitTypeSections =
  /^(feat|feats|features?|fix|fixes|bug ?fix(es)?|build|chores?|ci|docs|documentation|style|refactors?|refactoring|perf|performance( improvements)?|tests?|reverts?|miscellaneous|misc|other changes)$/i;

const escape = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

export type FinishOptions = { version: string; last: string; repo: string };

// The compare link of a release, none for the first.
export function compareUrl(o: FinishOptions): string | undefined {
  return o.last === "0.0.0" ? undefined : `https://github.com/${o.repo}/compare/v${o.last}...v${o.version}`;
}

// Points every compare link from the last release at the release's own tag, as the model never knows it.
function rewriteCompareLinks(text: string, o: FinishOptions): string {
  if (o.last === "0.0.0") return text;
  const from = new RegExp(
    `(https://github\\.com/${escape(o.repo)}/compare/v${escape(o.last)}\\.\\.\\.)[^\\s)\\]>"']+`,
    "g",
  );
  return text.replace(from, `$1v${o.version}`);
}

export type Finished = { notes: string; entry: string };

// Turns communique's draft into the notes & the CHANGELOG.md entry's body CI uses, or throws when the draft must fall
// back to the commit list.
export function finishDraft(draft: Draft, o: FinishOptions): Finished {
  const body = draft.release_body.trim();
  const changelog = draft.changelog.trim();
  if (!body) throw new Error("The draft has no release notes.");
  if (!/^\s*[-*+] \S/m.test(changelog)) throw new Error("The draft's changelog entry has no items.");

  // The PR body's hidden markers name the run whose artifacts are released & where its sections are. One written by the
  // model, which a reviewer wouldn't see, could swap the artifacts or cut real notes.
  if (/<!--\s*doup-release/i.test(body) || /<!--\s*doup-release/i.test(changelog)) {
    throw new Error("The draft holds a doup-release marker comment.");
  }

  // The model can't know the release's tag, so its Full Changelog link is replaced with one that's right once tagged.
  const url = compareUrl(o);
  const notesBody = rewriteCompareLinks(body, o)
    .split("\n")
    .filter((line) => !/^\s*(\*\*)?Full Changelog(\*\*)?\s*:/i.test(line))
    .join("\n")
    .trim();
  const notes = url ? `${notesBody}\n\n**Full Changelog**: ${url}` : notesBody;
  for (const name of headings(notes)) {
    if (commitTypeSections.test(name)) {
      throw new Error(`The draft's notes have a "${name}" section, named after a commit type.`);
    }
  }

  // The entry is committed as it is, so its sections are checked rather than trusted to the prompt.
  const entry = setHeadingLevels(rewriteCompareLinks(changelog, o));
  for (const name of headings(entry)) {
    if (!categories.includes(name)) throw new Error(`The draft's changelog entry has a "${name}" section.`);
  }

  return { notes, entry };
}

// A release's CHANGELOG.md entry: its version heading, linked to its comparison when there's an earlier release, & body.
export function changelogEntry(o: FinishOptions & { date: string; body: string }): string {
  const url = compareUrl(o);
  const title = url ? `[v${o.version}](${url})` : `v${o.version}`;
  return `## ${title} (${o.date})\n\n${setHeadingLevels(o.body.trim())}\n`;
}

// Today's date in UTC, as the entry's heading has it.
export const utcDate = (now = new Date()) => now.toISOString().slice(0, 10);

// Drafts & finishes the notes of the unreleased commits, & prints what CI would put in the release PR.
export async function printReleaseNotes(o: { version?: string; repo?: string; model?: string }): Promise<void> {
  const last = (await $`convco version`.cwd(root).text()).trim();
  const version = o.version || (await $`convco version --bump`.cwd(root).text()).trim();
  const { draft, coverage } = await draftReleaseNotes({ last, model: o.model });
  const repo = o.repo || draft.repo;
  const finished = finishDraft(draft, { version, last, repo });
  const entry = changelogEntry({ version, last, repo, date: utcDate(), body: finished.entry });

  console.log(`# Release notes of v${version}\n\n${finished.notes}\n`);
  console.log(`# CHANGELOG.md entry\n\n${entry}`);
  console.log(`# Coverage\n\n${coverage || "(communique wrote no coverage report)"}`);
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Drafts the release notes of the unreleased commits with communique, printing the notes, the " +
      "CHANGELOG.md entry & the coverage report the release PR would get. Changes no file.",
  })
    .extend(help(), schema())
    .flags({
      version: {
        type: "string",
        description: "The version being released, SemVer without a v prefix. Defaults to `convco version --bump`.",
      },
      repo: {
        type: "string",
        env: { name: "GITHUB_REPOSITORY" },
        description: "The repository, eg: owner/name. Defaults to the one communique.toml names.",
      },
      model: {
        type: "string",
        description: "The OpenCode model to draft with, instead of the one communique.toml names.",
      },
    })
    .action(async ({ flags }) => {
      await printReleaseNotes(flags);
    })
    .execute();
}
