import { describe, expect, test } from "bun:test";
import { $ } from "bun";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { gitChangedPaths, isDocs, parseNameStatus, scope } from "./pr-scope";

describe("isDocs", () => {
  test.each([
    "openspec/changes/foo/proposal.md",
    "docs/decisions/0001-x.md",
    ".claude/skills/adr/SKILL.md",
    ".apm/instructions/x.instructions.md",
    "openspec/changes/foo/.openspec.yaml",
    "apm.lock.yaml",
    "LICENSE",
  ])("%s is docs", (p) => expect(isDocs(p)).toBe(true));

  test.each([
    "projects/doup_cli/src/main.go",
    "Taskfile.yaml",
    ".github/workflows/pr-checks.yaml",
    "projects/doup_openrpc/SPEC.md",
    "projects/doup_openrpc/README.md",
    "projects/doup_selfupdate/src/testdata/README.md",
    "testdata/x.md",
  ])("%s is code", (p) => expect(isDocs(p)).toBe(false));
});

describe("scope", () => {
  test("only docs is docs", () => expect(scope(["README.md", "LICENSE"])).toBe("docs"));
  test("a mix is code", () => expect(scope(["README.md", "main.go"])).toBe("code"));
  test("no files is code", () => expect(scope([])).toBe("code"));
});

describe("parseNameStatus", () => {
  test("lists every path, & both paths of a rename", () =>
    expect(parseNameStatus("M\0README.md\0R087\0old.go\0docs/new.md\0A\0LICENSE\0")).toEqual([
      "README.md",
      "old.go",
      "docs/new.md",
      "LICENSE",
    ]));
  test("no output is no paths", () => expect(parseNameStatus("")).toEqual([]));
});

describe("gitChangedPaths", () => {
  // A throwaway repo: `head` branches from the first commit & makes `change`, then `master` moves on with a code change.
  async function pathsOf(change: (dir: string) => Promise<unknown>) {
    const dir = await mkdtemp(join(tmpdir(), "pr-scope-"));
    const git = async (...args: string[]) =>
      (await $`git -c user.name=t -c user.email=t@t -c commit.gpgsign=false ${args}`.cwd(dir).quiet().text()).trim();
    try {
      await git("init", "-q", "-b", "master");
      await Bun.write(join(dir, "README.md"), "hi\n");
      await Bun.write(join(dir, "main.go"), "package main\n");
      await git("add", ".");
      await git("commit", "-qm", "first");
      await git("checkout", "-qb", "head");
      await change(dir);
      await git("add", "-A");
      await git("commit", "-qm", "change");
      const head = await git("rev-parse", "HEAD");
      await git("checkout", "-q", "master");
      await Bun.write(join(dir, "main.go"), "package main // moved on\n");
      await git("commit", "-qam", "base moves on");
      const base = await git("rev-parse", "HEAD");
      return await gitChangedPaths({ base, head, cwd: dir });
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  }

  test("only the head's own changes count, not what the base gained", async () => {
    const paths = await pathsOf((dir) => Bun.write(join(dir, "README.md"), "changed\n"));
    expect(paths).toEqual(["README.md"]);
    expect(scope(paths)).toBe("docs");
  });

  test("a code change is code", async () => {
    const paths = await pathsOf((dir) => Bun.write(join(dir, "other.go"), "package main\n"));
    expect(paths).toEqual(["other.go"]);
    expect(scope(paths)).toBe("code");
  });

  test("renaming code to docs lists both paths, so is code", async () => {
    const paths = await pathsOf((dir) => $`git mv main.go main.md`.cwd(dir).quiet());
    expect(paths).toEqual(["main.go", "main.md"]);
    expect(scope(paths)).toBe("code");
  });
});
