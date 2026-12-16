import { describe, expect, test } from "bun:test";
import { runnerTarget } from "./platform.ts";

describe("runnerTarget", () => {
  test("maps Linux runners to their release archive", () => {
    expect(runnerTarget("linux", "x64")).toBe("linux-amd64");
    expect(runnerTarget("linux", "arm64")).toBe("linux-arm64");
  });

  test("rejects macOS & Windows runners", () => {
    expect(() => runnerTarget("darwin", "arm64")).toThrow("only supports Linux runners, not macOS");
    expect(() => runnerTarget("win32", "x64")).toThrow("only supports Linux runners, not Windows");
  });

  test("rejects an unsupported CPU", () => {
    expect(() => runnerTarget("linux", "ia32")).toThrow("ia32");
  });
});
