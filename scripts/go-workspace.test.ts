import { describe, expect, test } from "bun:test";
import { filterModules, testArgs } from "./go-workspace";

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
