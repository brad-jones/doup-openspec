import { describe, expect, test } from "bun:test";
import { isDocs, scope } from "./pr-scope";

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
