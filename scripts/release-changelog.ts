#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { z } from "zod";
import { nestHeadings } from "./release-notes";
import { findChangelogEntry, insertChangelogEntry, parseMarker, stripReleaseMetadata } from "./release-prepare";

// Keeps the release PR's CHANGELOG.md entry the same as its description's notes, which are what the GitHub release gets,
// so a hand edit of the description reaches both, see ADR-0067 & .github/workflows/release-changelog.yaml.

// The release PR's head branch, see ci-cd.yaml's release-prepare job.
const releaseBranch = "release/next";
const file = "CHANGELOG.md";

export type ReleasePr = { body: string; headRefName: string; isCrossRepository: boolean; state: string };

// Everything that reaches GitHub, so syncing can be tested without it.
export type Deps = {
  readPr: () => Promise<ReleasePr>;
  // The branch's CHANGELOG.md & its blob sha.
  readChangelog: (branch: string) => Promise<{ sha: string; content: string }>;
  // Commits it to the branch, which GitHub refuses when the file is no longer the blob `sha`.
  writeChangelog: (o: { branch: string; sha: string; content: string; message: string }) => Promise<void>;
};

// The changelog with the version's entry holding the description's notes, under the heading the entry already has, so
// its date stays. Nothing when there is no entry of that version, eg: the branch was just rebuilt for a newer one & the
// description is yet to follow.
export function syncChangelog(changelog: string, body: string): { version: string; changelog?: string } {
  // The web editor saves a description with CRLF line endings.
  const text = body.replaceAll("\r\n", "\n");
  const marker = parseMarker(text);
  if (!marker) throw new Error("The release PR's description has no doup-release marker, restore it.");
  const notes = stripReleaseMetadata(text).trim();
  if (!notes) throw new Error("The release PR's description has no notes.");

  const heading = findChangelogEntry(changelog, marker.version);
  if (heading === undefined) return { version: marker.version };
  const entry = `${heading}\n\n${nestHeadings(notes)}\n`;
  return { version: marker.version, changelog: insertChangelogEntry(changelog, entry, marker.version) };
}

// Commits the synced entry to the release PR's branch, when it differs. Returns what it did.
export async function syncReleaseChangelog(deps: Deps): Promise<string> {
  const pr = await deps.readPr();
  if (pr.headRefName !== releaseBranch || pr.isCrossRepository) throw new Error("This isn't the release PR.");
  if (pr.state !== "OPEN") return `The release PR is ${pr.state.toLowerCase()}, leaving ${file} as it is.`;

  const current = await deps.readChangelog(pr.headRefName);
  const { version, changelog } = syncChangelog(current.content, pr.body);
  if (changelog === undefined) return `${file} has no entry of v${version} to sync.`;
  if (changelog === current.content) return `The v${version} entry already matches the notes.`;

  // A `release` commit, which bumps no version & is left out of the notes.
  await deps.writeChangelog({
    branch: pr.headRefName,
    sha: current.sha,
    content: changelog,
    message: `release: v${version}\n\nSync the ${file} entry with the release PR's edited notes.`,
  });
  return `Synced the v${version} entry of ${file} with the notes.`;
}

const releasePr = z.object({
  body: z.string(),
  headRefName: z.string(),
  isCrossRepository: z.boolean(),
  state: z.string(),
});

function github(repo: string, pr: number): Deps {
  const contents = `repos/${repo}/contents/${file}`;
  return {
    readPr: async () =>
      releasePr.parse(
        await $`gh pr view ${pr} --repo ${repo} --json body,headRefName,isCrossRepository,state`.json(),
      ),
    // Read by its blob, as the contents API leaves out a file over 1 MB.
    readChangelog: async (branch) => {
      const sha = (await $`gh api ${`${contents}?ref=${branch}`} --jq .sha`.text()).trim();
      const content =
        await $`gh api ${`repos/${repo}/git/blobs/${sha}`} -H ${"Accept: application/vnd.github.raw+json"}`
          .text();
      return { sha, content };
    },
    writeChangelog: async ({ branch, sha, content, message }) => {
      const input = JSON.stringify({ branch, sha, message, content: Buffer.from(content).toString("base64") });
      await $`gh api --method PUT ${contents} --input - < ${Buffer.from(input)}`.quiet();
    },
  };
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Commits the release PR description's notes to its CHANGELOG.md entry, when they differ.",
  })
    .extend(help(), schema())
    .flags({
      repo: {
        type: "string",
        required: true,
        env: { name: "GITHUB_REPOSITORY" },
        description: "The repository, eg: owner/name.",
      },
    })
    .args({ name: "pr", description: "The release PR's number.", schema: z.coerce.number().int().positive() })
    .action(async ({ flags, args: { pr } }) => {
      console.log(await syncReleaseChangelog(github(flags.repo, pr)));
    })
    .execute();
}
