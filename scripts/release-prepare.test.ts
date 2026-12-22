import { $ } from "bun";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { actionBundle, actionManifest, actionSource } from "./release-artifacts";
import {
  formatArtifacts,
  formatMarker,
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
});

describe("stripReleaseMetadata", () => {
  test("leaves only the notes, edits included", () => {
    const body = `### Features\n\n* edited by hand\n\n${formatArtifacts("o/r", "123", "0.2.0", artifacts)}\n\n${
      formatMarker("123", "0.2.0")
    }\n`;
    expect(stripReleaseMetadata(body)).toBe("### Features\n\n* edited by hand\n");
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
