import { describe, expect, test } from "bun:test";
import { type Deps, type Mergeable, settle } from "./pr-mergeable";

// A fake clock that only moves when the code under test sleeps, & a GitHub that answers from a script of replies, one
// per poll (an Error is thrown, & the last reply repeats).
function fake(answers: (Mergeable | Error)[]) {
  let now = 0;
  const sleeps: number[] = [];
  let reads = 0;
  const next = <T>(list: T[], i: number) => list[Math.min(i, list.length - 1)] as T;
  const deps: Deps = {
    now: () => now,
    sleep: async (ms) => {
      sleeps.push(ms);
      now += ms;
    },
    readMergeable: async () => {
      const answer = next(answers, reads++);
      if (answer instanceof Error) throw answer;
      return { mergeable: answer, base: "master" };
    },
  };
  return { deps, sleeps, reads: () => reads, now: () => now };
}

describe("settle", () => {
  const opts = { intervalMs: 10_000, limitMs: 300_000 };

  test("passes on the first MERGEABLE", async () => {
    const f = fake(["MERGEABLE"]);
    expect(await settle(f.deps, opts)).toEqual({ result: "mergeable", base: "master" });
    expect(f.reads()).toBe(1);
    expect(f.sleeps).toEqual([]);
  });

  test("keeps polling through UNKNOWN, then passes", async () => {
    const f = fake(["UNKNOWN", "UNKNOWN", "MERGEABLE"]);
    expect((await settle(f.deps, opts)).result).toBe("mergeable");
    expect(f.reads()).toBe(3);
  });

  test("fails on CONFLICTING", async () => {
    const f = fake(["UNKNOWN", "CONFLICTING"]);
    expect((await settle(f.deps, opts)).result).toBe("conflicting");
  });

  test("is undetermined when the limit runs out", async () => {
    const f = fake(["UNKNOWN"]);
    expect((await settle(f.deps, opts)).result).toBe("undetermined");
    expect(f.now()).toBe(opts.limitMs);
  });

  test("retries an API error with back-off", async () => {
    const f = fake([new Error("rate limited"), new Error("rate limited"), "MERGEABLE"]);
    expect((await settle(f.deps, opts)).result).toBe("mergeable");
    expect(f.sleeps).toEqual([10_000, 20_000]);
  });

  test("is undetermined, not failed, when the API errors until the limit", async () => {
    const f = fake([new Error("boom")]);
    expect((await settle(f.deps, opts)).result).toBe("undetermined");
  });
});
