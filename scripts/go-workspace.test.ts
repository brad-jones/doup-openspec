import { describe, expect, test } from "bun:test";
import { filterModules, lintArgs, taggedModules, testArgs, unitTestEnv } from "./go-workspace";

const dirs = ["./projects/doup_cli", "./projects/doup_git", "./projects/doup_git/tests", "./projects/tests_util"];

describe("filterModules", () => {
  test("unit drops the /tests modules", () => {
    expect(filterModules(dirs, "unit")).toEqual([
      "./projects/doup_cli",
      "./projects/doup_git",
      "./projects/tests_util",
    ]);
  });

  test("integration keeps only the /tests modules", () => {
    expect(filterModules(dirs, "integration")).toEqual(["./projects/doup_git/tests"]);
  });

  test("no kind keeps every module", () => {
    expect(filterModules(dirs)).toEqual(dirs);
  });
});

describe("testArgs", () => {
  test("races only on linux", () => {
    expect(testArgs("./projects/doup_git", "unit", "linux")).toContain("-race");
    expect(testArgs("./projects/doup_git", "unit", "win32")).not.toContain("-race");
    expect(testArgs("./projects/doup_git", "unit", "darwin")).not.toContain("-race");
  });

  test("integration tests are never cached", () => {
    expect(testArgs("./projects/doup_git/tests", "integration", "linux")).toEqual(
      ["-f", "testname", "--", "-count=1", "-race", "./projects/doup_git/tests/..."],
    );
    expect(testArgs("./projects/doup_git", "unit", "linux")).not.toContain("-count=1");
  });
});

describe("the preview tagged passes", () => {
  test("only the CLI module has one", () => {
    expect(taggedModules(filterModules(dirs, "unit"))).toEqual(["./projects/doup_cli"]);
    expect(taggedModules(["./projects/doup_cli/tests", "./projects/doup_git"])).toEqual([]);
  });

  test("the tagged pass keeps the platform's race flags", () => {
    expect(testArgs("./projects/doup_cli", "unit", "linux", ["preview"])).toEqual(
      ["-f", "testname", "--", "-race", "-tags", "preview", "./projects/doup_cli/..."],
    );
    expect(testArgs("./projects/doup_cli", "unit", "win32", ["preview"])).toEqual(
      ["-f", "testname", "--", "-tags", "preview", "./projects/doup_cli/..."],
    );
  });

  test("the untagged passes are unchanged", () => {
    expect(testArgs("./projects/doup_cli", "unit", "linux")).not.toContain("-tags");
    expect(lintArgs("./projects/doup_cli")).toEqual(["run", "./projects/doup_cli/..."]);
    expect(lintArgs("./projects/doup_cli", ["preview"])).toEqual([
      "run",
      "--build-tags",
      "preview",
      "./projects/doup_cli/...",
    ]);
  });
});

describe("unitTestEnv", () => {
  test("drops the slow /mnt directories from PATH", () => {
    expect(unitTestEnv({ PATH: "/mnt/c/Windows:/usr/bin:/mnt/c/Users/me/bin:/usr/local/bin" }).PATH).toBe(
      "/usr/bin:/usr/local/bin",
    );
  });
});
