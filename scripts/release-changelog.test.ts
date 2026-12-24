import { describe, expect, test } from "bun:test";
import { type Deps, type ReleasePr, syncChangelog, syncReleaseChangelog } from "./release-changelog";
import { type BuildInput, buildRelease, formatMarker } from "./release-prepare";

const artifacts = [{ id: 11, name: "archives" }, { id: 22, name: "images" }, { id: 33, name: "action" }];
const older = "### [v0.1.8](https://x) (2026-12-23)\n\n#### Added\n\n* old\n";
const input: Omit<BuildInput, "drafted"> = {
  fallbackNotes: "#### Added\n\n* a thing",
  changelog: `# Changelog\n\n${older}`,
  version: "0.2.0",
  last: "0.1.8",
  repo: "o/r",
  runId: "123",
  artifacts,
  date: "2026-12-24",
};
const draft = {
  repo: "o/r",
  previous_ref: "v0.1.8",
  release_body: "doup can limit its pull requests.\n\n## Added\n\n- `pull_requests.max_open`.",
};
const drafted = buildRelease({ ...input, drafted: { draft: { draft, coverage: "- abc: included" } } });
const fallback = buildRelease({ ...input, drafted: { error: new Error("boom") } });

describe("syncChangelog", () => {
  test("changes nothing for an unedited description, drafted or fallen back", () => {
    for (const built of [drafted, fallback]) {
      expect(syncChangelog(built.changelog, built.body).changelog).toBe(built.changelog);
    }
  });

  test("puts an edit of the notes in the entry, keeping its heading & the earlier entries", () => {
    const body = drafted.body.replace("## Added\n\n- `pull_requests.max_open`.", "## Fixed\n\n- Edited by hand.");
    expect(syncChangelog(drafted.changelog, body).changelog).toBe(
      "# Changelog\n\n## [v0.2.0](https://github.com/o/r/compare/v0.1.8...v0.2.0) (2026-12-24)\n\n" +
        "doup can limit its pull requests.\n\n### Fixed\n\n- Edited by hand.\n\n" +
        `**Full Changelog**: https://github.com/o/r/compare/v0.1.8...v0.2.0\n\n${older}`,
    );
  });

  test("reads a description saved with CRLF line endings", () => {
    const body = drafted.body.replaceAll("\n", "\r\n");
    expect(syncChangelog(drafted.changelog, body).changelog).toBe(drafted.changelog);
  });

  test("keeps the entry whole when a section of the notes is headed by a version", () => {
    for (const title of ["v2 of the lock file", "v2.0.0 configuration", "v0.2.0 (the lock file)"]) {
      const body = drafted.body.replace("## Added", `## ${title}\n\nNew.\n\n## Added`);
      const once = syncChangelog(drafted.changelog, body).changelog!;
      expect(once).toContain(`### ${title}`);
      expect(syncChangelog(once, body).changelog).toBe(once);
    }
  });

  test("has nothing to write when there is no entry of the description's version", () => {
    const body = drafted.body.replace(formatMarker("123", "0.2.0"), formatMarker("123", "0.3.0"));
    expect(syncChangelog(drafted.changelog, body)).toEqual({ version: "0.3.0" });
  });

  test("refuses a description without its marker or its notes", () => {
    expect(() => syncChangelog(drafted.changelog, "just notes")).toThrow(/marker/);
    expect(() => syncChangelog(drafted.changelog, formatMarker("123", "0.2.0"))).toThrow(/no notes/);
  });
});

describe("syncReleaseChangelog", () => {
  const edited = drafted.body.replace("max_open", "max_new_per_hour");

  async function sync(pr: Partial<ReleasePr>) {
    const written: Parameters<Deps["writeChangelog"]>[0][] = [];
    const result = await syncReleaseChangelog({
      readPr: async () => ({
        body: edited,
        headRefName: "release/next",
        isCrossRepository: false,
        state: "OPEN",
        ...pr,
      }),
      readChangelog: async () => ({ sha: "abc", content: drafted.changelog }),
      writeChangelog: async (o) => void written.push(o),
    });
    return { result, written };
  }

  test("commits the edited entry to the release branch, over the file it read", async () => {
    const { written } = await sync({});
    expect(written).toHaveLength(1);
    expect(written[0]).toMatchObject({ branch: "release/next", sha: "abc" });
    expect(written[0]!.content).toContain("max_new_per_hour");
    expect(written[0]!.message).toStartWith("release: v0.2.0\n\n");
  });

  test("commits nothing when the entry matches, or the PR is no longer open", async () => {
    expect((await sync({ body: drafted.body })).written).toEqual([]);
    expect((await sync({ state: "MERGED" })).written).toEqual([]);
  });

  test("refuses another pull request, or a fork's", async () => {
    await expect(sync({ headRefName: "feature" })).rejects.toThrow("isn't the release PR");
    await expect(sync({ isCrossRepository: true })).rejects.toThrow("isn't the release PR");
  });
});
