import { describe, expect, test } from "bun:test";
import {
  agentInstructions,
  alreadyExplained,
  codexLogin,
  fetchThreads,
  filterPaths,
  openComment,
  parseRepo,
  selectThreads,
  shouldResolve,
  similarPaths,
  type Thread,
} from "./codex-resolve";

const thread = (over: Partial<Thread> & { author?: string }): Thread => ({
  id: "T1",
  isResolved: false,
  isOutdated: false,
  path: "a.go",
  line: 1,
  comments: [{ author: over.author ?? "chatgpt-codex-connector", body: "issue", url: "u" }],
  ...over,
});

describe("selectThreads", () => {
  test("keeps only open threads the author started, whether or not GraphQL adds [bot]", () => {
    const threads = [
      thread({ id: "open" }),
      thread({ id: "resolved", isResolved: true }),
      thread({ id: "claude", author: "claude" }),
      thread({ id: "replied", comments: [{ author: "brad-jones", body: "x", url: "u" }] }),
      thread({ id: "rest", author: codexLogin }),
    ];
    expect(selectThreads(threads, codexLogin).map((_) => _.id)).toEqual(["open", "rest"]);
  });
});

describe("shouldResolve", () => {
  test("only an explicit resolved verdict resolves", () => {
    expect(shouldResolve({ resolved: true, reason: "fixed" })).toBe(true);
    expect(shouldResolve({ resolved: false, reason: "still there" })).toBe(false);
    expect(shouldResolve(undefined)).toBe(false);
  });
});

describe("openComment", () => {
  test("states the reason & is recognised on a later run", () => {
    const verdict = { resolved: false, reason: "the fix drops the neutralisation" };
    const body = openComment(verdict, "abcdef1234567");
    expect(body).toContain("Left open at abcdef12: the fix drops the neutralisation");
    const t = thread({});
    expect(alreadyExplained(t, verdict)).toBe(false);
    t.comments.push({ author: "github-actions", body, url: "u2" });
    expect(alreadyExplained(t, verdict)).toBe(true);
  });
});

describe("parseRepo", () => {
  test("splits owner/name & rejects anything else", () => {
    expect(parseRepo("brad-jones/doup")).toEqual({ owner: "brad-jones", name: "doup" });
    expect(() => parseRepo("doup")).toThrow("owner/name");
    expect(() => parseRepo("a/b/c")).toThrow("owner/name");
  });
});

describe("fetchThreads", () => {
  test("follows pagination & maps missing authors to empty", async () => {
    const page = (id: string, next: string | null) => ({
      repository: {
        pullRequest: {
          reviewThreads: {
            pageInfo: { hasNextPage: next !== null, endCursor: next },
            nodes: [{
              id,
              isResolved: false,
              isOutdated: false,
              path: "a.go",
              line: null,
              comments: { nodes: [{ url: "u", body: "b", author: null }] },
            }],
          },
        },
      },
    });
    const cursors: unknown[] = [];
    const octokit = {
      graphql: async (_query: string, vars: { cursor: string | null }) => {
        cursors.push(vars.cursor);
        return vars.cursor === null ? page("one", "c1") : page("two", null);
      },
    };
    const threads = await fetchThreads(octokit as never, "o", "r", 1);
    expect(threads.map((_) => _.id)).toEqual(["one", "two"]);
    expect(threads[0]?.comments[0]?.author).toBe("");
    expect(cursors).toEqual([null, "c1"]);
  });
});

describe("filterPaths", () => {
  const paths = ["a/x.go", "a/y.go", "b/x.go"];

  test("filters by prefix & contained text", () => {
    expect(filterPaths(paths, { prefix: "a/" })).toBe("a/x.go\na/y.go");
    expect(filterPaths(paths, { contains: "x.go" })).toBe("a/x.go\nb/x.go");
    expect(filterPaths(paths, { prefix: "c/" })).toBe("(no matching paths)");
  });

  test("caps the list & says how to narrow it", () => {
    expect(filterPaths(paths, {}, 2)).toBe("a/x.go\na/y.go\n... [1 more, narrow it with prefix or contains]");
  });
});

describe("similarPaths", () => {
  test("finds the same file name in another directory", () => {
    expect(similarPaths(["a/x.go", "b/x.go", "b/y.go"], "wrong/dir/x.go")).toEqual(["a/x.go", "b/x.go"]);
  });
});

describe("agentInstructions", () => {
  test("only demands the decide tool when a decision model is given", () => {
    expect(agentInstructions()).not.toContain("MUST call the decide tool");
    expect(agentInstructions("jev-1.16")).toContain("MUST call the decide tool");
  });
});
