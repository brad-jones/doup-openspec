import { describe, expect, test } from "bun:test";
import { mergedRelease, type PullRequest } from "./release-context";
import { formatMarker } from "./release-prepare";

const pr = (over: Partial<PullRequest>): PullRequest => ({
  number: 7,
  body: `notes\n\n${formatMarker("123", "0.2.0")}`,
  merged_at: "2026-12-16T00:00:00Z",
  head: { ref: "release/next" },
  base: { ref: "master" },
  ...over,
});

describe("mergedRelease", () => {
  test("a merged release PR gives its release", () => {
    expect(mergedRelease([pr({})], "release/next", "master")).toEqual({
      "pr-number": "7",
      "run-id": "123",
      version: "0.2.0",
    });
  });

  test("other PRs, or an unmerged release PR, give none", () => {
    expect(mergedRelease([pr({ head: { ref: "feat/x" } })], "release/next", "master")).toBeUndefined();
    expect(mergedRelease([pr({ merged_at: null })], "release/next", "master")).toBeUndefined();
    expect(mergedRelease([], "release/next", "master")).toBeUndefined();
  });

  test("a merged release PR without a marker fails", () => {
    expect(() => mergedRelease([pr({ body: "notes" })], "release/next", "master")).toThrow("no doup-release marker");
  });
});
