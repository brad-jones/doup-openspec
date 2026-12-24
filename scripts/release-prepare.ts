#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { appendFile, copyFile } from "node:fs/promises";
import * as path from "node:path";
import semver from "semver";
import { z } from "zod";
import { actionBundle, actionManifest, actionSource, images, imageTags, releaseAssetNames } from "./release-artifacts";
import { changelogEntry, draftReleaseNotes, type DraftResult, finishDraft, tail, utcDate } from "./release-notes";

const root = path.join(import.meta.dir, "..");

// The release PR's body ends with a hidden marker that names the workflow run whose artifacts the PR releases, after a
// section on how the notes were drafted & a section listing those artifacts. All are stripped before the body becomes
// the GitHub release's notes.
const markerPattern = /<!--\s*doup-release\s+run-id=(\d+)\s+version=(\S+)\s*-->/g;
const reviewStart = "<!-- doup-release-review:start -->";
const reviewEnd = "<!-- doup-release-review:end -->";
const reviewPattern = /<!-- doup-release-review:start -->[\s\S]*?<!-- doup-release-review:end -->/g;
const artifactsStart = "<!-- doup-release-artifacts:start -->";
const artifactsEnd = "<!-- doup-release-artifacts:end -->";
const artifactsPattern = /<!-- doup-release-artifacts:start -->[\s\S]*?<!-- doup-release-artifacts:end -->/g;

// GitHub refuses a PR body over 65,536 characters. The body is kept under this, with room to spare for hand edits.
export const bodyLimit = 60_000;

// How much of a drafting error the PR body shows. The job summary & the log have it whole.
export const errorLimit = 2_000;

export function formatMarker(runId: string, version: string): string {
  return `<!-- doup-release run-id=${runId} version=${version} -->`;
}

// The last marker is the one release-prepare wrote, as it ends the body, whatever the notes above it hold.
export function parseMarker(body: string): { runId: string; version: string } | undefined {
  const match = [...body.matchAll(markerPattern)].at(-1);
  if (!match) return undefined;
  return { runId: match[1]!, version: match[2]! };
}

export function stripReleaseMetadata(body: string): string {
  return `${body.replace(reviewPattern, "").replace(artifactsPattern, "").replace(markerPattern, "").trim()}\n`;
}

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

// Cuts a report at a line so it fits in max characters, saying so & where the whole report is.
export function cutReport(report: string, max: number, whole: string): string {
  if (report.length <= max) return report;
  const note = `\n\n_The report is cut here, as the PR description has a size limit. ${whole} has the whole report._`;
  const kept: string[] = [];
  let length = note.length;
  for (const line of report.split("\n")) {
    if (length + line.length + 1 > max) break;
    kept.push(line);
    length += line.length + 1;
  }
  return `${kept.join("\n").trimEnd()}${note}`;
}

// The coverage report & the error come from the model & communique, so an HTML comment in them, eg: a doup-release
// marker echoed from a commit, could end this section early when it is stripped, & leak the rest into the published
// notes. They are defused: `&lt;` renders as `<` in Markdown, & the error is shown in a code block, where it can't.
const defuseMarkdown = (text: string) => text.replaceAll("<!--", "&lt;!--");
const defuseCode = (text: string) => text.replaceAll("<!--", "<!- -").replaceAll("-->", "- ->");

// The section on how the notes were drafted: the coverage report, collapsed, or why the draft failed.
export function formatReview(o: { coverage: string; budget: number; runUrl: string } | { error: string }): string {
  const content = "error" in o
    ? [
      "> [!WARNING]",
      "> The release notes couldn't be drafted, so they list the commits since the last release. Rewrite them for users",
      "> before merging, or run the workflow again. The error:",
      "",
      "~~~text",
      defuseCode(tail(o.error, errorLimit)).replaceAll("~~~", "~ ~ ~"),
      "~~~",
    ].join("\n")
    : [
      "<details>",
      "<summary>Release notes coverage: what each commit since the last release became in the notes</summary>",
      "",
      cutReport(
        defuseMarkdown(o.coverage || "communique wrote no coverage report."),
        Math.max(o.budget, 0),
        `The job summary of ${o.runUrl}`,
      ),
      "",
      "</details>",
    ].join("\n");
  return [reviewStart, "---", "", content, "", reviewEnd].join("\n");
}

// An entry's heading, as changelogEntry & convco write it: `## [v1.2.3](<compare link>) (<date>)`, or without the link.
// The whole line is matched, as a section of the notes may start with a version too, eg: `### v2.0.0 configuration`.
const isVersion = (line: string) =>
  /^#{2,3} (\[v\d+\.\d+\.\d+[^\]\s]*\]\([^)\s]*\)|v\d+\.\d+\.\d+\S*) \(\d{4}-\d{2}-\d{2}\)\s*$/.test(line);

function isThisVersion(version: string): (line: string) => boolean {
  const escaped = version.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const pattern = new RegExp(`^#{2,3} \\[?v${escaped}[\\]\\s(]`);
  return (line) => isVersion(line) && pattern.test(line);
}

// The heading line of the version's entry, if the changelog has one.
export function findChangelogEntry(changelog: string, version: string): string | undefined {
  return changelog.split("\n").find(isThisVersion(version));
}

// Puts a release's entry above the entries of earlier releases, replacing an entry of the same version (a rerun).
export function insertChangelogEntry(changelog: string, entry: string, version: string): string {
  let lines = changelog.split("\n");
  const existing = lines.findIndex(isThisVersion(version));
  if (existing >= 0) {
    const next = lines.findIndex((line, i) => i > existing && isVersion(line));
    lines = [...lines.slice(0, existing), ...(next >= 0 ? lines.slice(next) : [])];
  }

  const first = lines.findIndex(isVersion);
  const before = (first >= 0 ? lines.slice(0, first) : lines).join("\n").trimEnd();
  const after = first >= 0 ? lines.slice(first).join("\n").trim() : "";
  return `${[before, entry.trim(), after].filter((_) => _).join("\n\n")}\n`;
}

// The notes of one version, from `convco changelog -m 1`, without the changelog's header & the version's heading. convco
// heads a major or minor version with `##` & a patch version with `###`, eg: `### [v0.1.1](<compare link>) (<date>)`.
export function releaseNotes(changelog: string): string {
  const lines = changelog.split("\n");
  const heading = lines.findIndex((line) => /^#{2,3} \[?v\d/.test(line));
  return (heading >= 0 ? lines.slice(heading + 1) : lines).join("\n").trim();
}

export type RunArtifact = { id: number; name: string };

export function formatArtifacts(repo: string, runId: string, version: string, artifacts: RunArtifact[]): string {
  const run = `https://github.com/${repo}/actions/runs/${runId}`;
  const link = (name: string) => {
    const artifact = artifacts.find((_) => _.name === name);
    if (!artifact) throw new Error(`Run ${runId} has no ${name} artifact.`);
    return `[${name}](${run}/artifacts/${artifact.id})`;
  };

  const rows = [
    ...releaseAssetNames().map((name) => [name, "GitHub release", link("archives")]),
    ...images.flatMap((image) => imageTags(image, version).map((tag) => [tag, "ghcr.io", link("images")])),
    [actionBundle, "this PR (committed)", link("action")],
  ];

  return [
    artifactsStart,
    "---",
    "",
    "### Release Artifacts",
    "",
    `Built & tested by [workflow run ${runId}](${run}). Merging this PR publishes exactly these artifacts.`,
    "",
    "| Published Name | Published To | Built Artifact |",
    "| --- | --- | --- |",
    ...rows.map(([name, to, artifact]) => `| \`${name}\` | ${to} | ${artifact} |`),
    "",
    artifactsEnd,
  ].join("\n");
}

const runArtifacts = z.object({ artifacts: z.array(z.object({ id: z.number(), name: z.string() })) });

export async function listArtifacts(repo: string, runId: string): Promise<RunArtifact[]> {
  return runArtifacts.parse(await $`gh api ${`repos/${repo}/actions/runs/${runId}/artifacts?per_page=100`}`.json())
    .artifacts;
}

// The action is git ignored at the root, so it can't be committed by accident. Its action.yml is copied from its source
// & force-added with the bundle downloaded from this run, & create-pull-request commits them along with CHANGELOG.md.
export async function stageAction(repoRoot: string): Promise<void> {
  if (!(await Bun.file(path.join(repoRoot, actionBundle)).exists())) {
    throw new Error(`The action bundle ${actionBundle} is missing, was the action artifact downloaded?`);
  }
  await copyFile(path.join(repoRoot, actionSource), path.join(repoRoot, actionManifest));
  await $`git add --force ${actionManifest} ${actionBundle}`.cwd(repoRoot).quiet();
}

export type BuildInput = {
  // The draft, or what drafting threw.
  drafted: { draft: DraftResult } | { error: unknown };
  // convco's notes of this version, the commit list the notes fall back to.
  fallbackNotes: string;
  // master's CHANGELOG.md.
  changelog: string;
  version: string;
  last: string;
  repo: string;
  runId: string;
  artifacts: RunArtifact[];
  date: string;
};

export type Built = { changelog: string; body: string; summary: string; fallback?: string };

// Everything the release PR gets, from the draft or, when it can't be used, convco's commit list. Pure, so it is tested.
export function buildRelease(i: BuildInput): Built {
  const o = { version: i.version, last: i.last, repo: i.repo };
  const artifacts = formatArtifacts(i.repo, i.runId, i.version, i.artifacts);
  const marker = formatMarker(i.runId, i.version);
  const runUrl = `https://github.com/${i.repo}/actions/runs/${i.runId}`;
  // What every body holds besides the notes & the review section, & the blank lines between them.
  const fixed = artifacts.length + marker.length + 8;

  let fallback = "error" in i.drafted ? message(i.drafted.error) : undefined;
  let finished: { notes: string; coverage: string } | undefined;
  if ("draft" in i.drafted) {
    try {
      const notes = finishDraft(i.drafted.draft.draft, o);
      if (notes.length + fixed + 1_000 > bodyLimit) throw new Error("The drafted notes are too long for the PR body.");
      finished = { notes, coverage: i.drafted.draft.coverage };
    } catch (err) {
      fallback = message(err);
    }
  }

  if (finished) {
    const review = formatReview({
      coverage: finished.coverage,
      budget: bodyLimit - fixed - finished.notes.length - 1_000,
      runUrl,
    });
    return {
      changelog: insertChangelogEntry(
        i.changelog,
        changelogEntry({ ...o, date: i.date, body: finished.notes }),
        i.version,
      ),
      body: `${finished.notes}\n\n${review}\n\n${artifacts}\n\n${marker}\n`,
      summary: `## Release notes coverage\n\n${finished.coverage || "communique wrote no coverage report."}\n`,
    };
  }

  const reason = fallback ?? "No draft.";
  return {
    changelog: insertChangelogEntry(
      i.changelog,
      changelogEntry({ ...o, date: i.date, body: i.fallbackNotes }),
      i.version,
    ),
    body: `${i.fallbackNotes}\n\n${formatReview({ error: reason })}\n\n${artifacts}\n\n${marker}\n`,
    summary:
      `## Release notes\n\n> [!WARNING]\n> The release notes couldn't be drafted, so they list the commits.\n\n` +
      `~~~text\n${reason}\n~~~\n`,
    fallback: reason,
  };
}

export async function prepareRelease(version: string, repo: string, runId: string, bodyFile: string): Promise<void> {
  // convco works out the last release & the commit list the notes fall back to, exactly as before drafting.
  const last = (await $`convco version`.cwd(root).text()).trim();
  const fallbackNotes = releaseNotes(await $`convco changelog --no-wrap -m 1 -u ${version}`.cwd(root).text());

  // Drafting never blocks a release: whatever goes wrong, the PR still gets the commit list & the new artifacts.
  let drafted: BuildInput["drafted"];
  try {
    drafted = { draft: await draftReleaseNotes({ last }) };
  } catch (error) {
    drafted = { error };
  }

  const changelogFile = Bun.file(path.join(root, "CHANGELOG.md"));
  const built = buildRelease({
    drafted,
    fallbackNotes,
    changelog: (await changelogFile.exists()) ? await changelogFile.text() : "# Changelog\n",
    version,
    last,
    repo,
    runId,
    artifacts: await listArtifacts(repo, runId),
    date: utcDate(),
  });

  // The release's CHANGELOG.md entry & the action are committed to the release PR, they are the PR's only changes.
  await Bun.write(changelogFile, built.changelog);
  await stageAction(root);
  await Bun.write(bodyFile, built.body);

  if (built.fallback) {
    const line = built.fallback.replace(/\s+/g, " ").slice(0, 500);
    console.log(
      `::warning title=Release notes::The release notes couldn't be drafted, so they list the commits: ${line}`,
    );
  }
  const summary = Bun.env["GITHUB_STEP_SUMMARY"];
  if (summary) await appendFile(summary, built.summary);

  console.log(`--- Release PR body (${bodyFile}) ---`);
  console.log(built.body);
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description:
      "Prepares the release PR: drafts the notes, adds the release's entry to CHANGELOG.md, stages the action & writes " +
      "the PR body (notes, coverage, artifacts & marker).",
  })
    .extend(help(), schema())
    .flags({
      repo: {
        type: "string",
        required: true,
        env: { name: "GITHUB_REPOSITORY" },
        description: "The repository, eg: owner/name.",
      },
      "run-id": {
        type: "string",
        required: true,
        description: "The workflow run that built & tested the artifacts this release publishes.",
      },
      "body-file": {
        type: "path",
        required: true,
        description: "Where to write the PR body.",
      },
    })
    .args({
      name: "version",
      description: "The version to release, SemVer without a v prefix.",
      schema: z.string().refine((_) => semver.valid(_) === _, "must be a SemVer version without a v prefix"),
    })
    .action(async ({ flags, args: { version } }) => {
      await prepareRelease(version, flags.repo, flags["run-id"], flags["body-file"]);
    })
    .execute();
}
