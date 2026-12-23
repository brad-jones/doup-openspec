import { describe, expect, test } from "bun:test";
import { type Deps, type Job, type Mergeable, othersFinished, settle, watch } from "./pr-mergeable";

// A fake clock that only moves when the code under test sleeps, & a GitHub that answers from a script of replies, one
// per poll (an Error is thrown, & the last reply repeats).
function fake(answers: (Mergeable | Error)[], jobs: (Job[] | Error)[] = []) {
  let now = 0;
  const sleeps: number[] = [];
  let reads = 0;
  let jobReads = 0;
  const next = <T>(list: T[], i: number) => list[Math.min(i, list.length - 1)] as T;
  const deps: Deps & { readJobs: () => Promise<Job[]> } = {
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
    readJobs: async () => {
      const answer = next(jobs, jobReads++);
      if (answer instanceof Error) throw answer;
      return answer;
    },
  };
  return { deps, sleeps, reads: () => reads, now: () => now };
}

const job = (id: number, name: string, status = "in_progress"): Job => ({ id, name, status });
const self = job(1, "conflict-watch");
const running = [self, job(2, "checks"), job(3, "Test linux-amd64")];
const testsDone = [self, job(2, "checks", "completed"), job(3, "Test linux-amd64", "completed")];
const reviewing = [...testsDone, job(4, "review")];
const allDone = [...testsDone, job(4, "review", "completed"), job(5, "approve", "completed")];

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

describe("othersFinished", () => {
  test("ignores its own job", () => {
    expect(othersFinished(testsDone, "conflict-watch")).toBe(true);
    expect(othersFinished(running, "conflict-watch")).toBe(false);
  });

  test("is false with no other job", () => {
    expect(othersFinished([self], "conflict-watch")).toBe(false);
  });
});

describe("watch", () => {
  const opts = { intervalMs: 30_000, self: "conflict-watch" };

  test("keeps going after MERGEABLE", async () => {
    const f = fake(["MERGEABLE"], [running, running, running, allDone]);
    expect((await watch(f.deps, opts)).result).toBe("finished");
    expect(f.reads()).toBe(5);
  });

  test("fails on a CONFLICTING that appears late", async () => {
    const f = fake(["MERGEABLE", "MERGEABLE", "UNKNOWN", "MERGEABLE", "CONFLICTING"], [running, running, reviewing]);
    expect(await watch(f.deps, opts)).toEqual({ result: "conflicting", base: "master" });
    expect(f.reads()).toBe(5);
  });

  test("finishes once every other job is done, while still MERGEABLE or UNKNOWN", async () => {
    expect((await watch(fake(["MERGEABLE"], [allDone]).deps, opts)).result).toBe("finished");
    expect((await watch(fake(["UNKNOWN"], [allDone]).deps, opts)).result).toBe("finished");
  });

  test("ignores its own job, which is still running", async () => {
    const f = fake(["MERGEABLE"], [allDone]);
    expect((await watch(f.deps, opts)).result).toBe("finished");
    expect(allDone.find((_) => _.name === "conflict-watch")?.status).toBe("in_progress");
  });

  test("doesn't finish in the gap before GitHub creates the next job", async () => {
    // The tests are done & `review` doesn't exist yet on one poll, then it does.
    const f = fake(["MERGEABLE"], [testsDone, reviewing, reviewing, allDone]);
    expect((await watch(f.deps, opts)).result).toBe("finished");
    expect(f.reads()).toBe(5);
  });

  test("survives an API error or rate limit", async () => {
    const f = fake(["MERGEABLE", new Error("rate limited"), new Error("502"), "MERGEABLE", "CONFLICTING"], [running]);
    expect((await watch(f.deps, opts)).result).toBe("conflicting");
    expect(f.sleeps).toEqual([30_000, 30_000, 60_000, 30_000]);
  });

  test("survives an error reading the run's jobs", async () => {
    const f = fake(["MERGEABLE"], [new Error("rate limited"), allDone]);
    expect((await watch(f.deps, opts)).result).toBe("finished");
  });
});
