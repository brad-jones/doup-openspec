#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import * as path from "node:path";
import semver from "semver";
import { z } from "zod";
import { archiveNames, images, imageTags } from "./release-artifacts";

const root = path.join(import.meta.dir, "..");

// The release PR's body ends with a hidden marker that names the workflow run whose artifacts the PR releases, after a
// section listing those artifacts. Both are stripped before the body becomes the GitHub release's notes.
const markerPattern = /<!--\s*doup-release\s+run-id=(\d+)\s+version=(\S+)\s*-->/;
const artifactsStart = "<!-- doup-release-artifacts:start -->";
const artifactsEnd = "<!-- doup-release-artifacts:end -->";
const artifactsPattern = /<!-- doup-release-artifacts:start -->[\s\S]*?<!-- doup-release-artifacts:end -->/g;

export function formatMarker(runId: string, version: string): string {
  return `<!-- doup-release run-id=${runId} version=${version} -->`;
}

export function parseMarker(body: string): { runId: string; version: string } | undefined {
  const match = body.match(markerPattern);
  if (!match) return undefined;
  return { runId: match[1]!, version: match[2]! };
}

export function stripReleaseMetadata(body: string): string {
  return `${body.replace(artifactsPattern, "").replace(new RegExp(markerPattern, "g"), "").trim()}\n`;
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
    ...archiveNames().map((name) => [name, "GitHub release", link("archives")]),
    ...images.flatMap((image) => imageTags(image, version).map((tag) => [tag, "ghcr.io", link("images")])),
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

export async function prepareRelease(version: string, repo: string, runId: string, bodyFile: string): Promise<void> {
  // The whole changelog is committed to the release PR, that is the PR's only change.
  await Bun.write(path.join(root, "CHANGELOG.md"), await $`convco changelog --no-wrap -u ${version}`.cwd(root).text());

  // The notes of just this version start the PR body, & later become the GitHub release's notes.
  const notes = releaseNotes(await $`convco changelog --no-wrap -m 1 -u ${version}`.cwd(root).text());
  const artifacts = formatArtifacts(repo, runId, version, await listArtifacts(repo, runId));
  await Bun.write(bodyFile, `${notes}\n\n${artifacts}\n\n${formatMarker(runId, version)}\n`);

  console.log(`--- Release PR body (${bodyFile}) ---`);
  console.log(await Bun.file(bodyFile).text());
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Prepares the release PR: regenerates CHANGELOG.md & writes the PR body (notes, artifacts & marker).",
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
