import { describe, expect, test } from "bun:test";
import { filterModules, isE2EPackage, lintArgs, taggedModules, testArgs, testEnv, testPackages } from "./go-workspace";

const dirs = ["./projects/doup_cli", "./projects/doup_git", "./projects/doup_git/tests", "./projects/tests_util"];

describe("filterModules", () => {
  test("unit drops the /tests modules", () => {
    expect(filterModules(dirs, "unit")).toEqual([
      "./projects/doup_cli",
      "./projects/doup_git",
      "./projects/tests_util",
    ]);
  });

  test("integration & e2e keep only the /tests modules", () => {
    expect(filterModules(dirs, "integration")).toEqual(["./projects/doup_git/tests"]);
    expect(filterModules(dirs, "e2e")).toEqual(["./projects/doup_git/tests"]);
  });

  test("no kind keeps every module", () => {
    expect(filterModules(dirs)).toEqual(dirs);
  });
});

describe("testArgs", () => {
  test("races only on linux", () => {
    expect(testArgs(["./projects/doup_git/..."], "unit", "linux")).toContain("-race");
    expect(testArgs(["./projects/doup_git/..."], "unit", "win32")).not.toContain("-race");
    expect(testArgs(["./projects/doup_git/..."], "unit", "darwin")).not.toContain("-race");
  });

  test("e2e tests are never cached & their packages run one at a time", () => {
    expect(testArgs(["./projects/doup_git/tests/e2e/..."], "e2e", "linux")).toEqual(
      ["-f", "testname", "--", "-count=1", "-p", "1", "-race", "./projects/doup_git/tests/e2e/..."],
    );
    expect(testArgs(["./projects/doup_git/..."], "unit", "linux")).not.toContain("-count=1");
    expect(testArgs(["./projects/doup_git/tests/..."], "integration", "linux")).not.toContain("-count=1");
  });
});

describe("testPackages", () => {
  const listed = [
    "example.com/projects/doup_git/tests",
    "example.com/projects/doup_git/tests/e2e",
    "example.com/projects/doup_git/tests/e2e/fixture",
    "example.com/projects/doup_git/tests/gen",
  ];

  test("integration lists every package but those in an e2e directory", () => {
    expect(testPackages("integration", [], listed)).toEqual([
      "example.com/projects/doup_git/tests",
      "example.com/projects/doup_git/tests/gen",
    ]);
  });

  test("unit & e2e take whole trees", () => {
    expect(testPackages("unit", ["./projects/doup_git"])).toEqual(["./projects/doup_git/..."]);
    expect(testPackages("e2e", ["./projects/doup_git/tests"])).toEqual(["./projects/doup_git/tests/e2e/..."]);
  });

  test("only the e2e directory of a tests module is e2e", () => {
    expect(isE2EPackage("example.com/projects/doup_git/tests/e2e")).toBe(true);
    expect(isE2EPackage("example.com/projects/doup_git/tests/e2ex")).toBe(false);
    expect(isE2EPackage("example.com/projects/doup_git/src/e2e")).toBe(false);
  });
});

describe("the preview tagged passes", () => {
  test("only the CLI module has one", () => {
    expect(taggedModules(filterModules(dirs, "unit"))).toEqual(["./projects/doup_cli"]);
    expect(taggedModules(["./projects/doup_cli/tests", "./projects/doup_git"])).toEqual([]);
  });

  test("the tagged pass keeps the platform's race flags", () => {
    expect(testArgs(["./projects/doup_cli/..."], "unit", "linux", ["preview"])).toEqual(
      ["-f", "testname", "--", "-race", "-tags", "preview", "./projects/doup_cli/..."],
    );
    expect(testArgs(["./projects/doup_cli/..."], "unit", "win32", ["preview"])).toEqual(
      ["-f", "testname", "--", "-tags", "preview", "./projects/doup_cli/..."],
    );
  });

  test("the untagged passes are unchanged", () => {
    expect(testArgs(["./projects/doup_cli/..."], "unit", "linux")).not.toContain("-tags");
    expect(lintArgs("./projects/doup_cli")).toEqual(["run", "./projects/doup_cli/..."]);
    expect(lintArgs("./projects/doup_cli", ["preview"])).toEqual([
      "run",
      "--build-tags",
      "preview",
      "./projects/doup_cli/...",
    ]);
  });
});

describe("testEnv", () => {
  test("drops the slow /mnt directories from PATH", () => {
    expect(testEnv({ PATH: "/mnt/c/Windows:/usr/bin:/mnt/c/Users/me/bin:/usr/local/bin" }).PATH).toBe(
      "/usr/bin:/usr/local/bin",
    );
  });
});
