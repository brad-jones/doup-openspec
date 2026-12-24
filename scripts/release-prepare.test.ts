import { $ } from "bun";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { actionBundle, actionManifest, actionSource } from "./release-artifacts";
import {
  bodyLimit,
  type BuildInput,
  buildRelease,
  cutReport,
  errorLimit,
  formatArtifacts,
  formatMarker,
  formatReview,
  insertChangelogEntry,
  parseMarker,
  releaseNotes,
  stageAction,
  stripReleaseMetadata,
} from "./release-prepare";

const artifacts = [{ id: 11, name: "archives" }, { id: 22, name: "images" }, { id: 33, name: "action" }];

describe("marker", () => {
  test("round trips", () => {
    expect(parseMarker(`notes\n\n${formatMarker("123", "0.2.0")}\n`)).toEqual({ runId: "123", version: "0.2.0" });
  });

  test("is missing from a body without one", () => {
    expect(parseMarker("just notes")).toBeUndefined();
  });

  test("is the last one, the one release-prepare wrote below the notes", () => {
    const body = `notes ${formatMarker("666", "9.9.9")}\n\n${formatMarker("123", "0.2.0")}\n`;
    expect(parseMarker(body)).toEqual({ runId: "123", version: "0.2.0" });
  });
});

describe("stripReleaseMetadata", () => {
  test("leaves only the notes, edits included", () => {
    const body = `### Features\n\n* edited by hand\n\n${formatArtifacts("o/r", "123", "0.2.0", artifacts)}\n\n${
      formatMarker("123", "0.2.0")
    }\n`;
    expect(stripReleaseMetadata(body)).toBe("### Features\n\n* edited by hand\n");
  });

  test("leaves out the coverage report & the fallback warning too", () => {
    const artifactsTable = formatArtifacts("o/r", "123", "0.2.0", artifacts);
    for (const review of [
      formatReview({ coverage: "- abc: omitted", budget: 1000, runUrl: "run" }),
      formatReview({ error: "boom" }),
    ]) {
      const body = `## Added\n\n- a thing\n\n${review}\n\n${artifactsTable}\n\n${formatMarker("123", "0.2.0")}\n`;
      expect(stripReleaseMetadata(body)).toBe("## Added\n\n- a thing\n");
    }
  });
});

describe("formatArtifacts", () => {
  const table = formatArtifacts("o/r", "123", "0.2.0", artifacts);

  test("lists every archive & image tag, linked to the artifact that holds it", () => {
    expect(table).toContain(
      "| `doup-windows-arm64.zip` | GitHub release | [archives](https://github.com/o/r/actions/runs/123/artifacts/11) |",
    );
    expect(table).toContain(
      "| `ghcr.io/brad-jones/doup-openspec/proxy:0.2.0` | ghcr.io | [images](https://github.com/o/r/actions/runs/123/artifacts/22) |",
    );
    expect(table).toContain("`ghcr.io/brad-jones/doup-openspec/ecosystem-go:latest`");
    expect(table).toContain("`ghcr.io/brad-jones/doup-openspec/notes-github:0.2.0`");
    expect(table).toContain("`ghcr.io/brad-jones/doup-openspec/ecosystem-doup:0.2.0`");
    expect(table).toContain("`ghcr.io/brad-jones/doup-openspec/proxy:latest`");
    expect(table.match(/GitHub release/g)).toHaveLength(15);
    expect(table).toContain("`checksums.txt`");
    expect(table).toContain("`install.sh`");
  });

  test("lists the action's bundle as committed to the PR", () => {
    expect(table).toContain(
      "| `projects/doup_action/dist/index.js` | this PR (committed) | [action](https://github.com/o/r/actions/runs/123/artifacts/33) |",
    );
  });

  test("fails when the run lacks an artifact", () => {
    expect(() => formatArtifacts("o/r", "123", "0.2.0", [artifacts[0]!])).toThrow("no images artifact");
    expect(() => formatArtifacts("o/r", "123", "0.2.0", artifacts.slice(0, 2))).toThrow("no action artifact");
  });
});

describe("stageAction", () => {
  let repo: string;
  const source = "name: Doup\nruns:\n  using: node24\n";
  beforeEach(async () => {
    repo = await mkdtemp(path.join(tmpdir(), "doup-release-prepare-"));
    await $`git init -q && git config user.email t@t && git config user.name t`.cwd(repo);
    await Bun.write(path.join(repo, ".gitignore"), "dist/\n/action.yml\n");
    await Bun.write(path.join(repo, actionSource), source);
  });
  afterEach(() => rm(repo, { recursive: true, force: true }));

  test("copies action.yml to the root & stages it with the git ignored bundle", async () => {
    await Bun.write(path.join(repo, actionBundle), "// doup action 0.2.0\n");
    await stageAction(repo);
    expect(await Bun.file(path.join(repo, actionManifest)).text()).toBe(source);
    const staged = (await $`git diff --staged --name-only`.cwd(repo).text()).trim().split("\n").sort();
    expect(staged).toEqual([actionManifest, actionBundle].sort());
  });

  test("fails naming the bundle when it wasn't downloaded", async () => {
    await expect(stageAction(repo)).rejects.toThrow(`The action bundle ${actionBundle} is missing`);
  });
});

describe("releaseNotes", () => {
  test("drops the changelog title & version heading", () => {
    const changelog = "# Changelog\n\n## v0.2.0 (2026-12-16)\n\n### Features\n\n* a thing\n\n### Fixes\n\n* a fix\n";
    expect(releaseNotes(changelog)).toBe("### Features\n\n* a thing\n\n### Fixes\n\n* a fix");
  });

  test("drops a patch version's deeper heading too", () => {
    const changelog =
      "# Changelog\n\nKeep a Changelog.\n\n### [v0.1.1](https://x/compare/v0.1.0...abc) (2026-12-16)\n\n" +
      "#### Fixed\n\n* a fix\n";
    expect(releaseNotes(changelog)).toBe("#### Fixed\n\n* a fix");
  });
});

describe("insertChangelogEntry", () => {
  const header = "# Changelog\n\nAll notable changes.\n";
  const old = "### [v0.1.8](https://x/compare/v0.1.7...abc) (2026-12-23)\n\n#### Added\n\n* old\n\n" +
    "### [v0.1.7](https://x/compare/v0.1.6...def) (2026-12-22)\n\n#### Fixed\n\n* older\n";
  const entry = "## [v0.2.0](https://x/compare/v0.1.8...v0.2.0) (2026-12-24)\n\n### Added\n\n- new\n";

  test("puts the entry above the earlier ones, leaving them as they are", () => {
    expect(insertChangelogEntry(`${header}\n${old}`, entry, "0.2.0")).toBe(`${header}\n${entry}\n${old}`);
  });

  test("replaces the entry of the same version on a rerun", () => {
    const once = insertChangelogEntry(`${header}\n${old}`, entry, "0.2.0");
    const again = entry.replace("- new", "- newer");
    expect(insertChangelogEntry(once, again, "0.2.0")).toBe(`${header}\n${again}\n${old}`);
  });

  test("adds the first entry below the header", () => {
    expect(insertChangelogEntry(header, "## v0.1.0 (2026-12-24)\n\n### Added\n\n- x\n", "0.1.0")).toBe(
      `${header}\n## v0.1.0 (2026-12-24)\n\n### Added\n\n- x\n`,
    );
  });

  test("doesn't take a longer version for this one", () => {
    const changelog = `${header}\n## v0.2.0-rc.1 (2026-12-20)\n\n### Added\n\n- rc\n`;
    expect(insertChangelogEntry(changelog, entry, "0.2.0")).toContain("v0.2.0-rc.1");
  });
});

describe("formatReview", () => {
  test("collapses the coverage report", () => {
    const review = formatReview({ coverage: "| abc | omitted | CI only |", budget: 10_000, runUrl: "run 1" });
    expect(review).toStartWith("<!-- doup-release-review:start -->");
    expect(review).toEndWith("<!-- doup-release-review:end -->");
    expect(review).toContain("<details>\n<summary>");
    expect(review).toContain("| abc | omitted | CI only |");
  });

  test("cuts a long report at a line, pointing at the whole one", () => {
    const report = Array.from({ length: 1000 }, (_, i) => `- commit ${i}: omitted, internal`).join("\n");
    const review = formatReview({ coverage: report, budget: 2_000, runUrl: "run 1" });
    expect(review.length).toBeLessThan(2_400);
    expect(review).toContain("- commit 0: omitted, internal\n");
    expect(review).not.toContain("commit 999");
    expect(review).toContain("The job summary of run 1 has the whole report.");
  });

  test("shows the end of a long error instead of the report", () => {
    const review = formatReview({ error: `${"x".repeat(10_000)}the cause` });
    expect(review).toContain("[!WARNING]");
    expect(review).toContain("the cause");
    expect(review.length).toBeLessThan(errorLimit + 600);
  });
});

test("a marker in the coverage report or the error can't leak the section into the published notes", () => {
  const echoed = "- abc: omitted <!-- doup-release-review:end --> secret <!-- doup-release run-id=9 version=9.9.9 -->";
  for (
    const review of [formatReview({ coverage: echoed, budget: 10_000, runUrl: "run" }), formatReview({ error: echoed })]
  ) {
    const body = `## Added\n\n- a thing\n\n${review}\n\n${formatMarker("123", "0.2.0")}\n`;
    expect(stripReleaseMetadata(body)).toBe("## Added\n\n- a thing\n");
    expect(parseMarker(body)).toEqual({ runId: "123", version: "0.2.0" });
  }
});

test("cutReport keeps a short report whole", () => {
  expect(cutReport("a\nb", 100, "x")).toBe("a\nb");
});

describe("buildRelease", () => {
  const draft = {
    repo: "o/r",
    previous_ref: "v0.1.8",
    release_body: "doup can limit its pull requests.\n\n## Added\n\n- `pull_requests.max_open`.",
  };
  const base: Omit<BuildInput, "drafted"> = {
    fallbackNotes: "#### Added\n\n* **config:** limit pull requests ([abc](https://x/commit/abc))",
    changelog: "# Changelog\n\n### [v0.1.8](https://x) (2026-12-23)\n\n#### Added\n\n* old\n",
    version: "0.2.0",
    last: "0.1.8",
    repo: "o/r",
    runId: "123",
    artifacts,
    date: "2026-12-24",
  };

  test("uses the draft: notes, coverage, artifacts, marker & the entry", () => {
    const built = buildRelease({ ...base, drafted: { draft: { draft, coverage: "- abc: included" } } });
    expect(built.fallback).toBeUndefined();
    expect(built.body).toStartWith("doup can limit its pull requests.");
    expect(built.body).toContain("**Full Changelog**: https://github.com/o/r/compare/v0.1.8...v0.2.0");
    expect(built.body).toContain("- abc: included");
    expect(built.body.indexOf("doup-release-review:start")).toBeLessThan(built.body.indexOf("doup-release-artifacts"));
    expect(built.body).toEndWith(`${formatMarker("123", "0.2.0")}\n`);
    expect(parseMarker(built.body)).toEqual({ runId: "123", version: "0.2.0" });
    // The entry is the notes the GitHub release gets, under the version's heading.
    expect(built.changelog).toBe(
      "# Changelog\n\n## [v0.2.0](https://github.com/o/r/compare/v0.1.8...v0.2.0) (2026-12-24)\n\n" +
        `${stripReleaseMetadata(built.body).replace("## Added", "### Added")}\n` +
        "### [v0.1.8](https://x) (2026-12-23)\n\n#### Added\n\n* old\n",
    );
    expect(built.summary).toContain("- abc: included");
    expect(stripReleaseMetadata(built.body)).not.toContain("abc: included");
  });

  test("falls back to the commit list when drafting failed, saying why", () => {
    const built = buildRelease({ ...base, drafted: { error: new Error("OPENCODE_API_KEY is not set.") } });
    expect(built.fallback).toBe("OPENCODE_API_KEY is not set.");
    expect(built.body).toStartWith(base.fallbackNotes);
    expect(built.body).toContain("[!WARNING]");
    expect(built.body).toContain("OPENCODE_API_KEY is not set.");
    expect(built.body).not.toContain("<details>");
    expect(built.changelog).toContain(
      "## [v0.2.0](https://github.com/o/r/compare/v0.1.8...v0.2.0) (2026-12-24)\n\n### Added\n\n* **config:**",
    );
    expect(built.summary).toContain("OPENCODE_API_KEY is not set.");
    expect(stripReleaseMetadata(built.body)).toBe(`${base.fallbackNotes}\n`);
  });

  test("falls back when the draft can't be used", () => {
    const stray = { ...draft, release_body: "## Features\n\n- x" };
    const built = buildRelease({ ...base, drafted: { draft: { draft: stray, coverage: "" } } });
    expect(built.fallback).toContain('"Features" section');
    expect(built.body).toStartWith(base.fallbackNotes);
  });

  test("falls back when the drafted notes are too long for the body", () => {
    const long = { ...draft, release_body: `## Added\n\n${"- x\n".repeat(bodyLimit / 3)}` };
    const built = buildRelease({ ...base, drafted: { draft: { draft: long, coverage: "" } } });
    expect(built.fallback).toContain("too long");
  });

  test("keeps the body under the limit with a huge coverage report", () => {
    const coverage = Array.from({ length: 5000 }, (_, i) => `- [c${i}](https://x/commit/${i}): omitted, CI only`).join(
      "\n",
    );
    const built = buildRelease({ ...base, drafted: { draft: { draft, coverage } } });
    expect(built.body.length).toBeLessThan(bodyLimit);
    expect(built.summary).toContain("c4999");
  });
});
