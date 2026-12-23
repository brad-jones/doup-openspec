import { describe, expect, spyOn, test } from "bun:test";
import {
  type Action,
  apply,
  checksDescription,
  checksState,
  clampDescription,
  type Config,
  decide,
  decideUnqueue,
  describeAction,
  emptyState,
  isDoupPr,
  labelActions,
  type Lane,
  maxDescription,
  needsSettling,
  ordinal,
  parseConfig,
  parseState,
  placeDescription,
  type PullRequest,
  type QueueStatus,
  type Rebase,
  rebaseStartMinutes,
  renderNoticeboard,
  sameStatus,
  type Snapshot,
  type State,
  wantsLabel,
  willMergeLabel,
  type WorkflowRun,
} from "./merge-queue";

const repo = "brad-jones/doup-openspec";
const config: Config = { allowedEnablers: ["brad-jones"], depth: 1, releaseTimeoutMinutes: 10 };
const M1 = "1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa";
const M2 = "2222222bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb";
const minute = 60_000;
const t0 = Date.parse("2026-12-23T00:00:00.000Z");
const board = { number: 1, url: `https://github.com/${repo}/issues/1`, body: "" };

// A PR that is queued & ready, unless the test says otherwise.
function pr(number: number, over: Partial<PullRequest> = {}): PullRequest {
  return {
    id: `PR_${number}`,
    number,
    head: `head${number}`,
    headRef: `feature-${number}`,
    headRepository: repo,
    author: "brad-jones",
    isDraft: false,
    autoMerge: { enabledBy: "brad-jones" },
    reviewDecision: "APPROVED",
    unresolvedThreads: 0,
    checks: { state: "SUCCESS", runIds: [] },
    mergeable: "MERGEABLE",
    mergeStateStatus: "CLEAN",
    queueStatus: null,
    ...over,
  };
}

function snap(over: Partial<Snapshot> = {}): Snapshot {
  return {
    mode: "plan",
    repo,
    serverUrl: "https://github.com",
    defaultBranch: "master",
    master: { sha: M1, tree: "tree1" },
    prs: [],
    state: emptyState(),
    noticeboard: board,
    config,
    now: t0,
    runId: 100,
    labelled: [],
    appLogin: "brad-jones[bot]",
    updateBusy: false,
    ...over,
  };
}

const testing = (number: number, over: Partial<Lane> = {}): State => ({
  version: 1,
  lane: {
    base: M1,
    baseTree: "tree1",
    prs: [{ number, head: `head${number}` }],
    phase: "testing",
    runId: 100,
    startedAt: new Date(t0).toISOString(),
    ...over,
  },
  history: [],
  rebases: [],
});

const passed = (number: number, over: Partial<Lane> = {}): State =>
  testing(number, {
    phase: "passed",
    runId: 90,
    passedAt: new Date(t0).toISOString(),
    prs: [{ number, head: `head${number}`, expectedTree: "tested-tree" }],
    ...over,
  });

// Who pushed, for `decideUnqueue`: by default the PR's author, not the App.
const push = (pusher = "brad-jones") => ({ pusher, repo, appLogin: "brad-jones[bot]" });

const statuses = (actions: Action[]) =>
  Object.fromEntries(
    actions.flatMap((_) => _.type === "status" ? [[_.pr, `${_.status.state}: ${_.status.description}`]] : []),
  );
const of = <T extends Action["type"]>(actions: Action[], type: T) =>
  actions.filter((_): _ is Extract<Action, { type: T }> => _.type === type);

describe("parseConfig", () => {
  test("reads a valid file", () => {
    expect(parseConfig("allowed-enablers: [brad-jones]\ndepth: 1\nrelease-timeout-minutes: 10\n")).toEqual(config);
  });

  test("reads the repo's own file", async () => {
    const text = await Bun.file(`${import.meta.dir}/../.github/merge-queue.yaml`).text();
    expect(parseConfig(text)).toEqual(config);
  });

  test("rejects a missing key", () => {
    expect(() => parseConfig("depth: 1\nrelease-timeout-minutes: 10\n")).toThrow(/allowed-enablers/);
  });

  test("rejects a depth other than 1", () => {
    expect(() => parseConfig("allowed-enablers: [brad-jones]\ndepth: 2\nrelease-timeout-minutes: 10\n")).toThrow(
      /not supported yet, see docs\/merge-queue\.md/,
    );
  });
});

describe("enabling auto-merge queues a pull request", () => {
  test("auto-merge by an allowed login queues it, & it is tested", () => {
    const d = decide(snap({ prs: [pr(41)] }));
    expect(of(d.actions, "test")).toEqual([{ type: "test", pr: 41, head: "head41", base: M1 }]);
    expect(statuses(d.actions)[41]).toBe("pending: testing against master@1111111");
  });

  test("auto-merge by someone else doesn't", () => {
    const d = decide(snap({ prs: [pr(41, { autoMerge: { enabledBy: "some-agent" } })] }));
    expect(of(d.actions, "test")).toEqual([]);
    expect(statuses(d.actions)[41]).toBe("pending: waiting: auto-merge enabled by @some-agent, not allowed");
  });

  test("allowing the App later queues its PRs with no other change", () => {
    const app = pr(41, { autoMerge: { enabledBy: "brad-jones[bot]" } });
    expect(of(decide(snap({ prs: [app] })).actions, "test")).toEqual([]);
    const allowed = { ...config, allowedEnablers: ["brad-jones", "brad-jones[bot]"] };
    expect(of(decide(snap({ prs: [app], config: allowed })).actions, "test")).toHaveLength(1);
  });

  test("an open PR without auto-merge waits for it", () => {
    const d = decide(snap({ prs: [pr(41, { autoMerge: null })] }));
    expect(statuses(d.actions)[41]).toBe("pending: waiting: auto-merge not enabled");
    expect(d.state.lane).toBeNull();
  });
});

describe("only mergeable pull requests are tested", () => {
  const cases: [string, Partial<PullRequest>, string][] = [
    ["a draft", { isDraft: true }, "pending: waiting: draft"],
    ["no approval", { reviewDecision: "REVIEW_REQUIRED" }, "pending: waiting for approval"],
    ["changes requested", { reviewDecision: "CHANGES_REQUESTED" }, "pending: waiting for approval"],
    ["unresolved threads", { unresolvedThreads: 2 }, "pending: waiting: 2 unresolved threads"],
    ["checks still running", { checks: { state: "PENDING", runIds: [7] } }, "pending: waiting for checks"],
    ["no checks yet", { checks: { state: "MISSING", runIds: [] } }, "pending: waiting for checks"],
    ["checks failed", { checks: { state: "FAILURE", runIds: [] } }, "pending: waiting: checks failed"],
    ["checks cancelled", { checks: { state: "CANCELLED", runIds: [] } }, "pending: waiting: checks cancelled"],
    ["a conflict", { mergeable: "CONFLICTING" }, "pending: conflicts with master, rebase"],
    [
      "a conflict & not queued",
      { mergeable: "CONFLICTING", autoMerge: null },
      "pending: conflicts with master, rebase",
    ],
    ["a conflict & a draft", { mergeable: "CONFLICTING", isDraft: true }, "pending: conflicts with master, rebase"],
    ["a draft & not queued", { isDraft: true, autoMerge: null }, "pending: waiting: auto-merge not enabled"],
    [
      "a conflict & enabled by someone else",
      { mergeable: "CONFLICTING", autoMerge: { enabledBy: "someone" } },
      "pending: conflicts with master, rebase",
    ],
    [
      "a conflicting fork",
      { mergeable: "CONFLICTING", headRepository: "someone/fork" },
      "failure: pull requests from forks aren't accepted",
    ],
    ["mergeable unknown", { mergeable: "UNKNOWN" }, "pending: waiting: GitHub is checking for conflicts"],
    ["a fork", { headRepository: "someone/fork" }, "failure: pull requests from forks aren't accepted"],
    ["a deleted fork", { headRepository: "" }, "failure: pull requests from forks aren't accepted"],
  ];
  for (const [name, over, want] of cases) {
    test(`${name}: waits & says why`, () => {
      const d = decide(snap({ prs: [pr(41, over)] }));
      expect(of(d.actions, "test")).toEqual([]);
      expect(statuses(d.actions)[41]).toBe(want);
    });
  }

  test("a waiting PR's status links to the noticeboard", () => {
    const d = decide(snap({ prs: [pr(41, { autoMerge: null })] }));
    expect(of(d.actions, "status")[0]?.status.targetUrl).toBe(board.url);
  });
});

describe("one pull request is tested at a time, in order", () => {
  test("the lowest number goes first & the other waits 2nd", () => {
    const d = decide(snap({ prs: [pr(42), pr(41)] }));
    expect(of(d.actions, "test").map((_) => _.pr)).toEqual([41]);
    expect(statuses(d.actions)).toEqual({
      41: "pending: testing against master@1111111",
      42: "pending: 2nd in the queue, behind #41",
    });
  });

  test("each one is behind the one ahead of it", () => {
    const d = decide(snap({ prs: [pr(41), pr(42), pr(43)] }));
    expect(statuses(d.actions)[43]).toBe("pending: 3rd in the queue, behind #42");
  });

  test("a lower number arriving mid-test is tested next, & the lane carries on", () => {
    const d = decide(snap({ prs: [pr(40), pr(42)], state: testing(42, { runId: 90 }), laneRunActive: true }));
    expect(of(d.actions, "test")).toEqual([]);
    expect(d.state.lane?.prs[0]?.number).toBe(42);
    expect(statuses(d.actions)).toEqual({
      42: "pending: testing against master@1111111",
      40: "pending: 2nd in the queue, behind #42",
    });
  });

  test("a passed PR keeps its place", () => {
    const d = decide(snap({ prs: [pr(40), pr(42)], state: passed(42) }));
    expect(of(d.actions, "test")).toEqual([]);
    expect(statuses(d.actions)).toEqual({
      42: "success: passed on master@1111111",
      40: "pending: 2nd in the queue, behind #42",
    });
  });

  test("a status that is already right isn't posted again", () => {
    const current: QueueStatus = {
      state: "pending",
      description: "testing against master@1111111",
      targetUrl: `https://github.com/${repo}/actions/runs/90`,
    };
    const d = decide(
      snap({ prs: [pr(41, { queueStatus: current })], state: testing(41, { runId: 90 }), laneRunActive: true }),
    );
    expect(of(d.actions, "status")).toEqual([]);
  });
});

describe("passing the queue", () => {
  const reporting = (over: Partial<Snapshot> = {}) =>
    snap({
      mode: "report",
      prs: [pr(41)],
      state: testing(41),
      report: { result: "success", tree: "tested-tree" },
      ...over,
    });

  test("a pass on an unchanged head, master & auto-merge posts success", () => {
    const d = decide(reporting());
    expect(statuses(d.actions)[41]).toBe("success: passed on master@1111111");
    expect(d.state.lane).toMatchObject({ phase: "passed", prs: [{ number: 41, expectedTree: "tested-tree" }] });
    expect(of(d.actions, "status")[0]?.status.targetUrl).toBe(`https://github.com/${repo}/actions/runs/100`);
  });

  test("the next PR waits behind the passed one, & no tick is dispatched until it merges", () => {
    const d = decide(reporting({ prs: [pr(41), pr(42)] }));
    expect(statuses(d.actions)[42]).toBe("pending: 2nd in the queue, behind #41");
    expect(of(d.actions, "dispatch")).toEqual([]);
  });

  test("two PRs merge one after the other, each tested on the master of its time", () => {
    // #41 is tested on M1, passes & merges, making master M2.
    const plan1 = decide(snap({ prs: [pr(41), pr(42)] }));
    expect(of(plan1.actions, "test")[0]).toMatchObject({ pr: 41, base: M1 });
    const report1 = decide(reporting({ prs: [pr(41), pr(42)], state: plan1.state }));
    expect(report1.state.lane?.phase).toBe("passed");
    // The push tick after the merge records it & tests #42 on M2.
    const plan2 = decide(snap({
      prs: [pr(42)],
      master: { sha: M2, tree: "tested-tree" },
      state: report1.state,
      lanePr: { state: "MERGED", mergeTree: "tested-tree" },
      runId: 101,
    }));
    expect(plan2.state.history[0]).toMatchObject({ pr: 41, result: "merged" });
    expect(plan2.state.history[0]?.note).toBeUndefined();
    expect(of(plan2.actions, "test")[0]).toMatchObject({ pr: 42, base: M2 });
  });

  test("a merge of a different tree than was tested is noted", () => {
    const d = decide(snap({
      master: { sha: M2, tree: "other" },
      state: passed(41),
      lanePr: { state: "MERGED", mergeTree: "other" },
    }));
    expect(d.state.history[0]).toMatchObject({ result: "merged", note: "merged a different tree than was tested" });
  });
});

describe("a changed input invalidates a result", () => {
  const reporting = (over: Partial<Snapshot>) =>
    snap({ mode: "report", prs: [pr(41)], state: testing(41), report: { result: "success", tree: "t" }, ...over });

  test("master moving mid-test reports no pass, & the PR is tested again", () => {
    const d = decide(reporting({ master: { sha: M2, tree: "tree2" } }));
    expect(statuses(d.actions)[41]).toBe("pending: next in the queue");
    expect(d.state.lane).toBeNull();
    expect(d.state.history[0]).toMatchObject({ result: "invalidated", note: "master moved while being tested" });
    expect(of(d.actions, "dispatch")).toHaveLength(1);
  });

  test("a push mid-test reports no pass", () => {
    const d = decide(reporting({ prs: [pr(41, { head: "new", autoMerge: null })] }));
    expect(Object.values(statuses(d.actions))).not.toContain("success: passed on master@1111111");
    expect(d.state.history[0]?.result).toBe("invalidated");
  });

  test("auto-merge turned off mid-test reports no pass", () => {
    const d = decide(reporting({ prs: [pr(41, { autoMerge: null })] }));
    expect(statuses(d.actions)[41]).toBe("pending: waiting: auto-merge not enabled");
    expect(d.state.history[0]).toMatchObject({
      result: "invalidated",
      note: "its auto-merge was turned off while being tested",
    });
  });

  test("a failure on a master that has since moved isn't held against the PR", () => {
    const d = decide(reporting({ master: { sha: M2, tree: "tree2" }, report: { result: "failure", tree: "" } }));
    expect(of(d.actions, "disable-auto-merge")).toEqual([]);
    expect(d.state.history[0]?.result).toBe("invalidated");
  });
});

describe("a pass stops counting when master moves", () => {
  test("a passed PR that hasn't merged goes back to waiting & is tested again on the new master", () => {
    const d = decide(snap({
      prs: [pr(41, { queueStatus: { state: "success", description: "passed on master@1111111" } })],
      master: { sha: M2, tree: "tree2" },
      state: passed(41),
    }));
    expect(d.state.history[0]).toMatchObject({ pr: 41, result: "invalidated", note: "master moved after it passed" });
    expect(of(d.actions, "test")[0]).toMatchObject({ pr: 41, base: M2 });
    expect(statuses(d.actions)[41]).toBe("pending: testing against master@2222222");
  });

  test("a stray success on a PR the queue isn't vouching for is cleared", () => {
    const d = decide(snap({
      prs: [
        pr(41, { reviewDecision: null, queueStatus: { state: "success", description: "passed on master@0000000" } }),
      ],
    }));
    expect(statuses(d.actions)[41]).toBe("pending: waiting for approval");
  });
});

describe("pushing to a queued pull request unqueues it", () => {
  test("turns its auto-merge off, stops its test & wakes the queue", () => {
    const actions = decideUnqueue(pr(41), testing(41, { runId: 77 }), push());
    expect(actions.map((_) => _.type)).toEqual(["disable-auto-merge", "cancel-run", "dispatch"]);
    expect(of(actions, "cancel-run")[0]?.runId).toBe(77);
  });

  test("only wakes the queue for a PR that isn't queued or tested", () => {
    expect(decideUnqueue(pr(41, { autoMerge: null }), testing(42), push()).map((_) => _.type)).toEqual(["dispatch"]);
  });

  test("a passed PR's run isn't cancelled", () => {
    expect(decideUnqueue(pr(41), passed(41), push()).map((_) => _.type)).toEqual(["disable-auto-merge", "dispatch"]);
  });

  test("the next tick says auto-merge must be enabled again", () => {
    const d = decide(snap({ prs: [pr(41, { head: "new", autoMerge: null })], state: testing(41, { runId: 77 }) }));
    expect(statuses(d.actions)[41]).toBe("pending: waiting: auto-merge not enabled");
  });
});

describe("a failing pull request leaves the queue", () => {
  const failing = (over: Partial<PullRequest> = {}) =>
    decide(snap({
      mode: "report",
      prs: [pr(41, over), pr(42)],
      state: testing(41),
      report: { result: "failure", tree: "" },
    }));

  test("fails with a link, turns auto-merge off & wakes the queue for the next", () => {
    const d = failing();
    expect(statuses(d.actions)[41]).toBe("failure: failed on master@1111111");
    expect(of(d.actions, "status").find((_) => _.pr === 41)?.status.targetUrl).toBe(
      `https://github.com/${repo}/actions/runs/100`,
    );
    expect(of(d.actions, "disable-auto-merge")).toEqual([
      { type: "disable-auto-merge", pr: 41, id: "PR_41", reason: "failed on master@1111111" },
    ]);
    expect(statuses(d.actions)[42]).toBe("pending: next in the queue");
    expect(of(d.actions, "dispatch")).toHaveLength(1);
    expect(d.state.history[0]).toMatchObject({ pr: 41, result: "failed" });
  });

  test("the next tick tests the next PR without anyone acting", () => {
    const after = failing();
    const failure: QueueStatus = { state: "failure", description: "failed on master@1111111" };
    const d = decide(
      snap({ prs: [pr(41, { autoMerge: null, queueStatus: failure }), pr(42)], state: after.state, runId: 101 }),
    );
    expect(of(d.actions, "test")[0]?.pr).toBe(42);
    // The failure stays on #41 until it is queued again or pushed to.
    expect(statuses(d.actions)[41]).toBeUndefined();
  });

  test("re-enabling auto-merge after a flake queues it again", () => {
    const failure: QueueStatus = { state: "failure", description: "failed on master@1111111" };
    const d = decide(snap({ prs: [pr(41, { queueStatus: failure })] }));
    expect(of(d.actions, "test")[0]?.pr).toBe(41);
  });

  test("a conflict with master says to rebase", () => {
    expect(statuses(failing({ mergeable: "CONFLICTING" }).actions)[41]).toBe("failure: conflicts with master, rebase");
  });

  test("a rebase that conflicted in the test says to rebase, even when GitHub's merge check missed it", () => {
    const d = decide(snap({
      mode: "report",
      prs: [pr(41)],
      state: testing(41),
      report: { result: "failure", tree: "", conflict: true },
    }));
    expect(statuses(d.actions)[41]).toBe("failure: conflicts with master, rebase");
    expect(of(d.actions, "disable-auto-merge").map((_) => _.pr)).toEqual([41]);
  });
});

describe("the queue never stalls", () => {
  test("a cancelled test drops its lane & wakes the queue", () => {
    const d = decide(
      snap({ mode: "report", prs: [pr(41)], state: testing(41), report: { result: "cancelled", tree: "" } }),
    );
    expect(d.state.lane).toBeNull();
    expect(d.state.history[0]?.result).toBe("cancelled");
    expect(of(d.actions, "dispatch")).toHaveLength(1);
  });

  test("a lane whose run ended without reporting is dropped & tested again", () => {
    const d = decide(snap({ prs: [pr(41)], state: testing(41, { runId: 90 }), laneRunActive: false, runId: 101 }));
    expect(d.state.history[0]).toMatchObject({ result: "cancelled", note: "its run ended without reporting" });
    expect(of(d.actions, "test")[0]).toMatchObject({ pr: 41 });
    expect(d.state.lane?.runId).toBe(101);
  });

  test("a lane whose PR was closed is dropped", () => {
    const d = decide(snap({ prs: [], state: passed(41), lanePr: { state: "CLOSED" } }));
    expect(d.state.history[0]).toMatchObject({ result: "closed" });
    expect(d.state.lane).toBeNull();
  });

  test("a PR that becomes ready is picked up by the next tick", () => {
    expect(of(decide(snap({ prs: [pr(41, { checks: { state: "PENDING", runIds: [7] } })] })).actions, "test"))
      .toEqual([]);
    expect(of(decide(snap({ prs: [pr(41)] })).actions, "test")).toHaveLength(1);
  });

  test("a report with nothing left to test dispatches nothing", () => {
    const d = decide(
      snap({
        mode: "report",
        prs: [pr(41, { autoMerge: null })],
        state: testing(41),
        report: { result: "failure", tree: "" },
      }),
    );
    expect(of(d.actions, "dispatch")).toEqual([]);
  });

  test("a report never starts a test itself", () => {
    const d = decide(snap({ mode: "report", prs: [pr(41)] }));
    expect(of(d.actions, "test")).toEqual([]);
    expect(of(d.actions, "dispatch")).toHaveLength(1);
  });
});

describe("a passed pull request that doesn't merge is released", () => {
  test("fails after the timeout, saying why GitHub blocks it, & tests the next", () => {
    const d = decide(snap({
      prs: [pr(41, { mergeStateStatus: "BLOCKED", unresolvedThreads: 1 }), pr(42)],
      state: passed(41),
      now: t0 + 11 * minute,
    }));
    expect(statuses(d.actions)[41]).toBe("failure: passed but didn't merge: blocked");
    expect(of(d.actions, "disable-auto-merge").map((_) => _.pr)).toEqual([41]);
    expect(d.state.history[0]?.result).toBe("timed-out");
    expect(of(d.actions, "test")[0]?.pr).toBe(42);
  });

  test("waits until the timeout", () => {
    const d = decide(snap({ prs: [pr(41)], state: passed(41), now: t0 + 9 * minute }));
    expect(d.state.lane?.phase).toBe("passed");
    expect(of(d.actions, "disable-auto-merge")).toEqual([]);
  });
});

describe("the release pull request", () => {
  const release = (behindBy: number) =>
    pr(50, {
      headRef: "release/next",
      autoMerge: null,
      reviewDecision: null,
      checks: { state: "MISSING", runIds: [] },
      behindBy,
    });

  test("passes when built from the current master, without being tested", () => {
    const d = decide(snap({ prs: [release(0)] }));
    expect(statuses(d.actions)[50]).toBe("success: built from master@1111111");
    expect(of(d.actions, "test")).toEqual([]);
  });

  test("waits when master has moved since it was built", () => {
    expect(statuses(decide(snap({ prs: [release(3)] })).actions)[50]).toBe(
      "pending: waiting for release-prepare to rebuild",
    );
  });

  test("a fork's release/next branch is just a fork", () => {
    const fork = pr(51, { headRef: "release/next", headRepository: "someone/fork", behindBy: 0 });
    expect(statuses(decide(snap({ prs: [fork] })).actions)[51]).toBe(
      "failure: pull requests from forks aren't accepted",
    );
  });
});

describe("the noticeboard", () => {
  test("shows the PR being tested & against which master, then the queue in order", () => {
    const d = decide(
      snap({ prs: [pr(41), pr(42), pr(43), pr(44, { reviewDecision: null }), pr(45, { autoMerge: null })] }),
    );
    const body = of(d.actions, "noticeboard")[0]!.body;
    expect(body).toContain("| #41 | `1111111` | testing |");
    expect(body).toContain("| 2nd | #42 | 2nd in the queue, behind #41 |");
    expect(body).toContain("| 3rd | #43 | 3rd in the queue, behind #42 |");
    expect(body).toContain("| - | #44 | waiting for approval |");
    expect(body).not.toContain("#45");
    expect(body.indexOf("#42")).toBeLessThan(body.indexOf("#43"));
  });

  test("is rewritten first, before the statuses & the test", () => {
    expect(decide(snap({ prs: [pr(41)] })).actions[0]?.type).toBe("noticeboard");
  });

  test("isn't rewritten when nothing changed", () => {
    const first = decide(snap({ prs: [pr(41)] }));
    const body = of(first.actions, "noticeboard")[0]!.body;
    const again = decide(snap({
      prs: [pr(41, {
        queueStatus: {
          state: "pending",
          description: "testing against master@1111111",
          targetUrl: `https://github.com/${repo}/actions/runs/100`,
        },
      })],
      state: first.state,
      noticeboard: { ...board, body: body.replaceAll("\n", "\r\n") },
      laneRunActive: true,
      labelled: [41],
    }));
    expect(again.actions).toEqual([]);
  });

  test("keeps the last 20 outcomes", () => {
    const history = Array.from({ length: 20 }, (_, i) => ({ at: "x", pr: i, result: "merged" as const, base: M1 }));
    const d = decide(
      snap({
        prs: [],
        state: { version: 1, lane: passed(41).lane, history, rebases: [] },
        lanePr: { state: "MERGED" },
      }),
    );
    expect(d.state.history).toHaveLength(20);
    expect(d.state.history[0]?.pr).toBe(41);
  });

  test("round-trips its state", () => {
    const state: State = {
      ...passed(41),
      history: [{ at: "x", pr: 40, result: "failed", base: M1, runId: 9, note: "a <!-- --> b" }],
    };
    const body = renderNoticeboard({
      repo,
      serverUrl: "https://github.com",
      defaultBranch: "master",
      state,
      queue: [],
    });
    expect(body).not.toContain("a <!-- --> b -->");
    expect(parseState(body)).toEqual(state);
  });

  test("a hand-edited body starts from an empty state", () => {
    const body = renderNoticeboard({
      repo,
      serverUrl: "https://github.com",
      defaultBranch: "master",
      state: passed(41),
      queue: [],
    });
    expect(parseState(body.replace('"phase":"passed"', '"phase":"done"'))).toEqual(emptyState());
    expect(parseState(body.replace("{", "{oops"))).toEqual(emptyState());
  });

  test("a body without the comment starts from an empty state", () => {
    expect(parseState("Someone replaced everything.")).toEqual(emptyState());
    expect(parseState(null)).toEqual(emptyState());
  });

  test("an edited noticeboard is rebuilt & a pass it can't vouch for is tested again", () => {
    const success: QueueStatus = { state: "success", description: "passed on master@1111111" };
    const d = decide(
      snap({
        prs: [pr(41, { queueStatus: success })],
        state: parseState("garbage"),
        noticeboard: { ...board, body: "garbage" },
      }),
    );
    expect(of(d.actions, "noticeboard")).toHaveLength(1);
    expect(statuses(d.actions)[41]).toBe("pending: testing against master@1111111");
  });

  test("a missing noticeboard is created", () => {
    expect(of(decide(snap({ noticeboard: null })).actions, "noticeboard")).toHaveLength(1);
  });
});

describe("status helpers", () => {
  test("ordinals", () => {
    expect([1, 2, 3, 4, 11, 12, 13, 21, 22, 23, 101, 111].map(ordinal)).toEqual([
      "1st",
      "2nd",
      "3rd",
      "4th",
      "11th",
      "12th",
      "13th",
      "21st",
      "22nd",
      "23rd",
      "101st",
      "111th",
    ]);
  });

  test("places", () => {
    expect(placeDescription(2, 41)).toBe("2nd in the queue, behind #41");
    expect(placeDescription(1, undefined)).toBe("next in the queue");
  });

  test("descriptions are capped at 140 characters", () => {
    expect(clampDescription("x".repeat(140))).toHaveLength(140);
    const long = clampDescription("x".repeat(500));
    expect(long).toHaveLength(maxDescription);
    expect(long.endsWith("…")).toBe(true);
    const d = decide(snap({ prs: [pr(41, { autoMerge: { enabledBy: "a".repeat(200) } })] }));
    expect(of(d.actions, "status")[0]!.status.description.length).toBeLessThanOrEqual(140);
  });

  test("a status is the same when its state & description are", () => {
    const a: QueueStatus = { state: "pending", description: "x", targetUrl: "u1" };
    expect(sameStatus(a, { state: "pending", description: "x", targetUrl: "u2" })).toBe(true);
    expect(sameStatus(a, { state: "success", description: "x" })).toBe(false);
    expect(sameStatus(null, a)).toBe(false);
    const run = (id: number): QueueStatus => ({
      state: "pending",
      description: "testing against master@1111111",
      targetUrl: `https://github.com/${repo}/actions/runs/${id}`,
    });
    expect(sameStatus(run(1), run(1))).toBe(true);
    expect(sameStatus(run(1), run(2))).toBe(false);
  });
});

describe("a pull request's own checks", () => {
  const run = (id: number, status: string, conclusion: string | null, updated: string): WorkflowRun => ({
    id,
    status,
    conclusion,
    updated_at: `2026-12-23T${updated}Z`,
  });

  test("no runs yet", () => {
    expect(checksState([])).toEqual({ state: "MISSING", runIds: [] });
  });

  test("one running", () => {
    expect(checksState([run(1, "in_progress", null, "07:00:00")])).toEqual({ state: "PENDING", runIds: [1] });
    expect(checksState([run(1, "queued", null, "07:00:00")])).toEqual({ state: "PENDING", runIds: [1] });
  });

  test("one passed, one failed", () => {
    expect(checksState([run(1, "completed", "success", "07:00:00")]).state).toBe("SUCCESS");
    expect(checksState([run(1, "completed", "failure", "07:00:00")]).state).toBe("FAILURE");
  });

  // #75 on 2026-12-23: one push started two runs on head 390bb650, & the concurrency group cancelled the newer one.
  test("two runs from one push, the higher id cancelled", () => {
    const cancelled = run(51273492977, "completed", "cancelled", "07:12:26");
    expect(checksState([run(51273492563, "in_progress", null, "07:30:00"), cancelled])).toEqual({
      state: "PENDING",
      runIds: [51273492563],
    });
    expect(checksState([run(51273492563, "completed", "success", "07:52:00"), cancelled]).state).toBe("SUCCESS");
  });

  test("a failed run re-run to success", () => {
    expect(checksState([run(1, "completed", "success", "09:00:00")]).state).toBe("SUCCESS");
    expect(checksState([run(1, "in_progress", null, "08:30:00")]).state).toBe("PENDING");
  });

  test("two runs still going are both cancel targets", () => {
    expect(checksState([run(1, "queued", null, "07:00:00"), run(2, "in_progress", null, "07:00:01")]).runIds)
      .toEqual([1, 2]);
  });

  test("every outcome has a description", () => {
    expect(checksDescription("SUCCESS")).toBeNull();
    expect(checksDescription("MISSING")).toBe("waiting for checks");
    expect(checksDescription("PENDING")).toBe("waiting for checks");
    expect(checksDescription("FAILURE")).toBe("waiting: checks failed");
    expect(checksDescription("CANCELLED")).toBe("waiting: checks cancelled");
    expect(checksDescription("TIMED_OUT")).toBe("waiting: checks timed out");
    expect(checksDescription("STARTUP_FAILURE")).toBe("waiting: checks failed to start");
    expect(checksDescription("ACTION_REQUIRED")).toBe("waiting: checks need approval");
    expect(checksDescription("NEUTRAL")).toBe("waiting: checks neutral");
    expect(checksDescription("SKIPPED")).toBe("waiting: checks skipped");
    expect(checksDescription("STALE")).toBe("waiting: checks stale");
    expect(checksDescription("SOMETHING_NEW")).toBe("waiting: checks something new");
  });

  test("an unknown mergeable is settled for queued PRs & PRs whose checks are going", () => {
    const pending = { checks: { state: "PENDING", runIds: [7] } };
    expect(needsSettling(pr(41, { mergeable: "UNKNOWN" }), repo, config)).toBe(true);
    expect(needsSettling(pr(41, { mergeable: "UNKNOWN", autoMerge: null, ...pending }), repo, config)).toBe(true);
    expect(needsSettling(pr(41, { mergeable: "UNKNOWN", autoMerge: null }), repo, config)).toBe(false);
    expect(needsSettling(pr(41, { mergeable: "MERGEABLE", ...pending }), repo, config)).toBe(false);
    expect(needsSettling(pr(50, { mergeable: "UNKNOWN", headRef: "release/next", ...pending }), repo, config))
      .toBe(false);
  });
});

describe("a tick cancels the checks of a pull request that now conflicts", () => {
  const going = (...runIds: number[]) => ({ checks: { state: "PENDING", runIds } });
  const cancels = (d: ReturnType<typeof decide>) => of(d.actions, "cancel-run").map((_) => _.runId);

  test("a conflicting PR whose checks are going has them cancelled, after its status", () => {
    const d = decide(snap({ prs: [pr(41, { autoMerge: null, mergeable: "CONFLICTING", ...going(7) })] }));
    expect(cancels(d)).toEqual([7]);
    expect(of(d.actions, "cancel-run")[0]?.reason).toBe("#41 conflicts with master");
    expect(statuses(d.actions)[41]).toBe("pending: conflicts with master, rebase");
    const order = d.actions.map((_) => _.type);
    expect(order.indexOf("status")).toBeLessThan(order.indexOf("cancel-run"));
  });

  test("every run still going is cancelled", () => {
    const d = decide(snap({ prs: [pr(41, { mergeable: "CONFLICTING", ...going(7, 8) })] }));
    expect(cancels(d)).toEqual([7, 8]);
  });

  test("in a report too", () => {
    const d = decide(snap({ mode: "report", prs: [pr(41, { mergeable: "CONFLICTING", ...going(7) })] }));
    expect(cancels(d)).toEqual([7]);
  });

  const left: [string, Partial<PullRequest>][] = [
    ["checks ended", { mergeable: "CONFLICTING", checks: { state: "FAILURE", runIds: [] } }],
    ["mergeable unknown", { mergeable: "UNKNOWN", ...going(7) }],
    ["mergeable", { mergeable: "MERGEABLE", ...going(7) }],
    ["the release PR", {
      headRef: "release/next",
      autoMerge: null,
      mergeable: "CONFLICTING",
      ...going(7),
      behindBy: 0,
    }],
  ];
  for (const [name, over] of left) {
    test(`${name}: nothing is cancelled`, () => {
      expect(cancels(decide(snap({ prs: [pr(41, over)] })))).toEqual([]);
    });
  }

  test("the lane's own test run is never cancelled for a conflict", () => {
    const d = decide(snap({ prs: [pr(41, { mergeable: "CONFLICTING", ...going(7) })], state: testing(41) }));
    expect(cancels(d)).toEqual([7]);
    // testing() puts the lane's test in run 100.
    expect(cancels(d)).not.toContain(100);
  });

  test("the step summary names the run, the PR & why", () => {
    expect(describeAction({ type: "cancel-run", runId: 7, reason: "#41 conflicts with master" })).toBe(
      "cancel run 7 (#41 conflicts with master)",
    );
  });
});

describe("the will-merge label", () => {
  const labels = (actions: Action[]) => ({
    label: of(actions, "label").map((_) => _.pr),
    unlabel: of(actions, "unlabel").map((_) => _.pr),
  });
  const release = pr(50, { headRef: "release/next" });

  describe("who carries it", () => {
    const yes: [string, Partial<PullRequest>][] = [
      ["a ready PR", {}],
      ["checks running", { checks: { state: "PENDING", runIds: [7] } }],
      ["an unsettled mergeable", { mergeable: "UNKNOWN" }],
    ];
    for (const [name, over] of yes) {
      test(`${name}: carries it`, () => expect(wantsLabel(pr(41, over), repo, config)).toBe(true));
    }

    const no: [string, PullRequest][] = [
      ["no auto-merge", pr(41, { autoMerge: null })],
      ["auto-merge by a login that isn't allowed", pr(41, { autoMerge: { enabledBy: "some-agent" } })],
      ["the release PR", release],
      ["a fork", pr(41, { headRepository: "someone/fork" })],
      ["a draft", pr(41, { isDraft: true })],
      ["not approved", pr(41, { reviewDecision: "REVIEW_REQUIRED" })],
      ["an unresolved thread", pr(41, { unresolvedThreads: 1 })],
      ["a conflict", pr(41, { mergeable: "CONFLICTING" })],
      ["no checks run on its head", pr(41, { checks: { state: "MISSING", runIds: [] } })],
      ...["FAILURE", "CANCELLED", "TIMED_OUT", "STARTUP_FAILURE", "ACTION_REQUIRED"].map((state): [
        string,
        PullRequest,
      ] => [`checks ${state.toLowerCase()}`, pr(41, { checks: { state, runIds: [] } })]),
    ];
    for (const [name, it] of no) {
      test(`${name}: doesn't carry it`, () => expect(wantsLabel(it, repo, config)).toBe(false));
    }
  });

  test("a newly qualifying PR is labelled", () => {
    expect(labels(decide(snap({ prs: [pr(41)] })).actions)).toEqual({ label: [41], unlabel: [] });
  });

  test("a queued PR that needs someone isn't labelled, & loses a label it had", () => {
    const d = decide(
      snap({ prs: [pr(41, { reviewDecision: "REVIEW_REQUIRED" }), pr(42, { isDraft: true })], labelled: [42] }),
    );
    expect(labels(d.actions)).toEqual({ label: [], unlabel: [42] });
  });

  test("a passed PR that gets a new thread loses its label", () => {
    const d = decide(snap({ prs: [pr(41, { unresolvedThreads: 1 })], state: passed(41), labelled: [41] }));
    expect(labels(d.actions)).toEqual({ label: [], unlabel: [41] });
  });

  test("an unqueued PR loses its label", () => {
    const d = decide(snap({ prs: [pr(41, { autoMerge: null })], labelled: [41] }));
    expect(labels(d.actions)).toEqual({ label: [], unlabel: [41] });
  });

  test("a PR failing in the queue loses its label in the same report", () => {
    const d = decide(snap({
      mode: "report",
      prs: [pr(41), pr(42)],
      state: testing(41),
      report: { result: "failure", tree: "" },
      labelled: [41, 42],
    }));
    expect(of(d.actions, "disable-auto-merge").map((_) => _.pr)).toEqual([41]);
    expect(labels(d.actions)).toEqual({ label: [], unlabel: [41] });
  });

  test("a release timeout loses the label in the same tick", () => {
    const d = decide(snap({
      prs: [pr(41, { mergeStateStatus: "BLOCKED" })],
      state: passed(41),
      now: t0 + 11 * minute,
      labelled: [41],
    }));
    expect(d.state.history[0]?.result).toBe("timed-out");
    expect(labels(d.actions)).toEqual({ label: [], unlabel: [41] });
  });

  test("a merged lane PR, a closed PR & a PR retargeted away from master lose their labels", () => {
    // None of them is an open PR into master any more, so none is in the snapshot's PRs.
    const d = decide(snap({
      prs: [pr(44)],
      master: { sha: M2, tree: "tested-tree" },
      state: passed(41),
      lanePr: { state: "MERGED", mergeTree: "tested-tree" },
      labelled: [41, 42, 43, 44],
    }));
    expect(d.state.history[0]).toMatchObject({ pr: 41, result: "merged" });
    expect(labels(d.actions)).toEqual({ label: [], unlabel: [41, 42, 43] });
  });

  test("a label added by hand to a PR without auto-merge is removed, & doesn't queue it", () => {
    const d = decide(snap({ prs: [pr(41, { autoMerge: null })], labelled: [41] }));
    expect(statuses(d.actions)[41]).toBe("pending: waiting: auto-merge not enabled");
    expect(of(d.actions, "test")).toEqual([]);
    expect(labels(d.actions).unlabel).toEqual([41]);
  });

  test("a label removed by hand from a qualifying PR is put back, & it keeps its place", () => {
    const d = decide(snap({ prs: [pr(41)], state: testing(41, { runId: 90 }), laneRunActive: true, labelled: [] }));
    expect(d.state.lane?.prs[0]?.number).toBe(41);
    expect(labels(d.actions).label).toEqual([41]);
  });

  test("the release PR & a fork are never labelled", () => {
    const d = decide(snap({ prs: [{ ...release, behindBy: 0 }, pr(42, { headRepository: "someone/fork" })] }));
    expect(labels(d.actions)).toEqual({ label: [], unlabel: [] });
  });

  test("label actions come after every other action", () => {
    const d = decide(snap({
      mode: "report",
      prs: [pr(41), pr(42), pr(43)],
      state: testing(41),
      report: { result: "failure", tree: "" },
      labelled: [41],
    }));
    const types = d.actions.map((_) => _.type);
    const first = types.findIndex((_) => _ === "label" || _ === "unlabel");
    expect(first).toBeGreaterThan(0);
    expect(types.slice(first).every((_) => _ === "label" || _ === "unlabel")).toBe(true);
    expect(types).toContain("dispatch");
  });

  test("unknown labels give no label actions, & otherwise the same actions", () => {
    const over = { prs: [pr(41), pr(42, { autoMerge: null })] };
    const known = decide(snap({ ...over, labelled: [42] }));
    const unknown = decide(snap({ ...over, labelled: null }));
    expect(labels(unknown.actions)).toEqual({ label: [], unlabel: [] });
    expect(unknown.actions).toEqual(known.actions.filter((_) => _.type !== "label" && _.type !== "unlabel"));
  });

  test("its actions are described", () => {
    expect(describeAction({ type: "label", pr: 41 })).toBe(`#41: add the ${willMergeLabel.name} label`);
    expect(describeAction({ type: "unlabel", pr: 41 })).toBe("#41: remove the will-merge label");
  });
});

describe("labelling GitHub", () => {
  type Ctx = Parameters<typeof apply>[0];
  // A stub of the App's client: each label call records itself, & rejects for the PRs in `failing`.
  const stub = (failing: number[], createFails: boolean | number = false) => {
    const calls: string[] = [];
    const call = (name: string) => async (args: { issue_number?: number }) => {
      calls.push(`${name}${args.issue_number ? ` #${args.issue_number}` : ""}`);
      if (name === "createLabel" && createFails) {
        throw Object.assign(new Error("createLabel failed"), { status: createFails === true ? 422 : createFails });
      }
      if (failing.includes(args.issue_number ?? -1)) throw new Error(`${name} failed`);
      return {};
    };
    const app = {
      rest: {
        issues: { createLabel: call("createLabel"), addLabels: call("addLabels"), removeLabel: call("removeLabel") },
      },
    };
    const ctx = { app, owner: "brad-jones", name: "doup-openspec", repo, dryRun: false } as unknown as Ctx;
    return { ctx, calls };
  };
  const nothing = { noticeboard: null, defaultBranch: "master" };

  test("creates the label once, before adding it, & removes it", async () => {
    const { ctx, calls } = stub([]);
    await apply(ctx, nothing, [{ type: "label", pr: 41 }, { type: "label", pr: 42 }, { type: "unlabel", pr: 43 }]);
    expect(calls).toEqual(["createLabel", "addLabels #41", "addLabels #42", "removeLabel #43"]);
  });

  test("a failing label call is logged & the actions after it still run", async () => {
    const { ctx, calls } = stub([41, 43], true);
    const logged = spyOn(console, "log").mockImplementation(() => {});
    try {
      await apply(ctx, nothing, [{ type: "label", pr: 41 }, { type: "unlabel", pr: 43 }, { type: "label", pr: 44 }]);
      const lines = logged.mock.calls.map((_) => String(_[0]));
      expect(lines.some((_) => _.includes("Couldn't add #41's will-merge label: addLabels failed"))).toBe(true);
      expect(lines.some((_) => _.includes("Couldn't remove #43's will-merge label: removeLabel failed"))).toBe(true);
    } finally {
      logged.mockRestore();
    }
    expect(calls).toEqual(["createLabel", "addLabels #41", "removeLabel #43", "addLabels #44"]);
  });

  test("a label that can't be created for any reason but already existing isn't added grey, & is tried again", async () => {
    const { ctx, calls } = stub([], 503);
    const logged = spyOn(console, "log").mockImplementation(() => {});
    try {
      await apply(ctx, nothing, [{ type: "label", pr: 41 }, { type: "label", pr: 42 }]);
      const lines = logged.mock.calls.map((_) => String(_[0]));
      expect(lines.some((_) => _.includes("Couldn't add #41's will-merge label: createLabel failed"))).toBe(true);
    } finally {
      logged.mockRestore();
    }
    expect(calls).toEqual(["createLabel", "createLabel"]);
  });

  test("the labels subcommand keeps only a decision's label actions", () => {
    // #41 passed but timed out, so it is failed & unqueued, & #42 is tested next.
    const d = decide(snap({
      prs: [pr(41, { mergeStateStatus: "BLOCKED" }), pr(42), pr(43, { autoMerge: null })],
      state: passed(41),
      now: t0 + 11 * minute,
      labelled: [41, 43],
      noticeboard: null,
    }));
    expect(d.actions.map((_) => _.type)).toEqual(
      expect.arrayContaining(["noticeboard", "status", "disable-auto-merge", "test"]),
    );
    expect(labelActions(d)).toEqual([
      { type: "label", pr: 42 },
      { type: "unlabel", pr: 41 },
      { type: "unlabel", pr: 43 },
    ]);
  });
});

// --- doup's pull requests -------------------------------------------------------------------------------------------

// A queued doup PR, from a doup/ branch of this repo, opened by the App, that conflicts with master.
const doup = (number: number, over: Partial<PullRequest> = {}) =>
  pr(number, {
    headRef: `doup/go/latest/dep-${number}`,
    author: "brad-jones[bot]",
    mergeable: "CONFLICTING",
    ...over,
  });
const asked = (pr: number, over: Partial<Rebase> = {}): Rebase => ({
  pr,
  head: `head${pr}`,
  base: M1,
  at: new Date(t0 - 10 * minute).toISOString(),
  ...over,
});
const withAsks = (...rebases: Rebase[]): State => ({ ...emptyState(), rebases });
const rebuilding = "pending: conflicts with master, doup is rebuilding it";
const rebase = "pending: conflicts with master, rebase";

describe("doup's pull requests", () => {
  test("isDoupPr needs a doup/ branch of this repo, opened by the App, & a known App", () => {
    const app = "brad-jones[bot]";
    expect(isDoupPr(doup(42), repo, app)).toBe(true);
    expect(isDoupPr(doup(42, { headRef: "fix-login" }), repo, app)).toBe(false);
    expect(isDoupPr(doup(42, { author: "brad-jones" }), repo, app)).toBe(false);
    expect(isDoupPr(doup(42, { headRepository: "someone/fork" }), repo, app)).toBe(false);
    expect(isDoupPr(doup(42, { author: "" }), repo, "")).toBe(false);
  });
});

describe("a queued doup pull request that conflicts is rebuilt", () => {
  test("after the PR ahead of it merged, it is rebuilt, says so, & stays queued", () => {
    const d = decide(snap({ master: { sha: M2, tree: "tree2" }, prs: [doup(42)] }));
    expect(of(d.actions, "rebase")).toEqual([{ type: "rebase", prs: [42], reason: "#42 conflicts with master" }]);
    expect(statuses(d.actions)[42]).toBe(rebuilding);
    expect(of(d.actions, "disable-auto-merge")).toEqual([]);
    expect(d.state.rebases).toEqual([{ pr: 42, head: "head42", base: M2, at: new Date(t0).toISOString() }]);
  });

  test("several at once are rebuilt by one run, lowest number first", () => {
    const d = decide(snap({ prs: [doup(43), doup(42), pr(41)] }));
    expect(of(d.actions, "rebase").map((_) => _.prs)).toEqual([[42, 43]]);
  });

  test("its status links to the noticeboard", () => {
    const d = decide(snap({ prs: [doup(42)] }));
    expect(of(d.actions, "status")[0]?.status.targetUrl).toBe(board.url);
  });

  for (
    const [name, over] of [
      ["not a doup branch", { headRef: "fix-login" }],
      ["a doup branch someone else opened", { author: "brad-jones" }],
      ["a fork's doup branch", { headRepository: "someone/fork" }],
      ["not queued", { autoMerge: null }],
      ["queued by someone not allowed", { autoMerge: { enabledBy: "copilot" } }],
      ["not conflicting", { mergeable: "MERGEABLE" }],
      ["not settled yet", { mergeable: "UNKNOWN" }],
    ] as [string, Partial<PullRequest>][]
  ) {
    test(`${name}: isn't rebuilt`, () => {
      const d = decide(snap({ prs: [doup(42, over)] }));
      expect(of(d.actions, "rebase")).toEqual([]);
      expect(d.state.rebases).toEqual([]);
      expect(statuses(d.actions)[42]).not.toBe(rebuilding);
    });
  }

  test("an unknown App makes no PR a doup PR", () => {
    const d = decide(snap({ appLogin: "", prs: [doup(42, { author: "" })] }));
    expect(of(d.actions, "rebase")).toEqual([]);
    expect(statuses(d.actions)[42]).toBe(rebase);
  });

  test("a fork's doup branch says forks aren't accepted", () => {
    const d = decide(snap({ prs: [doup(42, { headRepository: "someone/fork" })] }));
    expect(statuses(d.actions)[42]).toBe("failure: pull requests from forks aren't accepted");
  });

  test("the release PR isn't rebuilt", () => {
    const release = doup(50, { headRef: "release/next", behindBy: 1 });
    expect(of(decide(snap({ prs: [release] })).actions, "rebase")).toEqual([]);
  });

  test("a doup PR whose queue test conflicted is failed & unqueued, not rebuilt", () => {
    const d = decide(snap({
      mode: "report",
      prs: [doup(42)],
      state: testing(42),
      report: { result: "failure", tree: "", conflict: true },
    }));
    expect(statuses(d.actions)[42]).toBe("failure: conflicts with master, rebase");
    expect(of(d.actions, "disable-auto-merge").map((_) => _.pr)).toEqual([42]);
    expect(of(d.actions, "rebase")).toEqual([]);
  });

  test("report asks for a rebuild too", () => {
    const d = decide(snap({
      mode: "report",
      prs: [pr(41), doup(42)],
      state: testing(41),
      report: { result: "success", tree: "t" },
    }));
    expect(of(d.actions, "rebase").map((_) => _.prs)).toEqual([[42]]);
  });

  test("the rebuild comes after the statuses & cancels, & the noticeboard first", () => {
    const d = decide(snap({ noticeboard: null, prs: [doup(42, { checks: { state: "PENDING", runIds: [7] } })] }));
    expect(d.actions.map((_) => _.type)).toEqual(["noticeboard", "status", "cancel-run", "rebase"]);
  });
});

describe("a rebuild never runs alongside a dependency update", () => {
  test("while update.yaml is busy, nothing is asked or recorded, & it says it is rebuilding", () => {
    const d = decide(snap({ updateBusy: true, prs: [doup(42)] }));
    expect(of(d.actions, "rebase")).toEqual([]);
    expect(d.state.rebases).toEqual([]);
    expect(statuses(d.actions)[42]).toBe(rebuilding);
  });

  test("once it is idle again, the next tick asks", () => {
    const d = decide(snap({ updateBusy: false, prs: [doup(42)] }));
    expect(of(d.actions, "rebase").map((_) => _.prs)).toEqual([[42]]);
  });

  test("a fresh ask for one PR holds back another's, as its run may not be listed yet", () => {
    const recent = asked(42, { at: new Date(t0 - (rebaseStartMinutes * minute) / 2).toISOString() });
    const d = decide(snap({ prs: [doup(42), doup(43)], state: withAsks(recent) }));
    expect(of(d.actions, "rebase")).toEqual([]);
    expect(statuses(d.actions)[42]).toBe(rebuilding);
    expect(statuses(d.actions)[43]).toBe(rebuilding);
  });

  test("a fresh ask survives master moving, so the tick after still holds back", () => {
    const recent = asked(42, { at: new Date(t0 - minute / 2).toISOString() });
    const moved = { master: { sha: M2, tree: "tree2" } };
    const first = decide(snap({ ...moved, prs: [doup(42), doup(43)], state: withAsks(recent) }));
    expect(of(first.actions, "rebase")).toEqual([]);
    expect(first.state.rebases).toEqual([recent]);
    const second = decide(snap({ ...moved, now: t0 + 1000, prs: [doup(42), doup(43)], state: first.state }));
    expect(of(second.actions, "rebase")).toEqual([]);
    expect(statuses(second.actions)[42]).toBe(rebuilding);
  });

  test("once that ask is stale, its PR is asked for again on the new master", () => {
    const moved = { master: { sha: M2, tree: "tree2" } };
    const d = decide(snap({ ...moved, prs: [doup(42)], state: withAsks(asked(42)) }));
    expect(of(d.actions, "rebase").map((_) => _.prs)).toEqual([[42]]);
    expect(d.state.rebases.map((_) => _.base)).toEqual([M2]);
  });

  test("an older ask doesn't hold another back", () => {
    const d = decide(snap({ prs: [doup(42), doup(43)], state: withAsks(asked(42)) }));
    expect(of(d.actions, "rebase").map((_) => _.prs)).toEqual([[43]]);
  });
});

describe("a rebuild is asked for once per head & master", () => {
  test("a rebuild that ended & left the PR as it was isn't asked for again, & it asks for a rebase", () => {
    const d = decide(snap({ prs: [doup(42)], state: withAsks(asked(42)) }));
    expect(of(d.actions, "rebase")).toEqual([]);
    expect(statuses(d.actions)[42]).toBe(rebase);
    expect(d.state.rebases).toEqual([asked(42)]);
  });

  test("while update.yaml is busy after an ask, it still says it is rebuilding", () => {
    const d = decide(snap({ updateBusy: true, prs: [doup(42)], state: withAsks(asked(42)) }));
    expect(statuses(d.actions)[42]).toBe(rebuilding);
  });

  test("master moving after a failed rebuild asks again, on the new master", () => {
    const d = decide(snap({ master: { sha: M2, tree: "tree2" }, prs: [doup(42)], state: withAsks(asked(42)) }));
    expect(of(d.actions, "rebase").map((_) => _.prs)).toEqual([[42]]);
    expect(d.state.rebases.map((_) => _.base)).toEqual([M2]);
  });

  test("a new head asks again", () => {
    const d = decide(snap({ prs: [doup(42, { head: "rebuilt" })], state: withAsks(asked(42)) }));
    expect(of(d.actions, "rebase").map((_) => _.prs)).toEqual([[42]]);
  });

  test("stale asks are dropped: closed PRs, new heads & old masters", () => {
    const state = withAsks(asked(40), asked(41, { head: "old" }), asked(42, { base: M2 }), asked(43));
    const d = decide(snap({ prs: [pr(41), doup(42, { mergeable: "MERGEABLE" }), doup(43)], state }));
    expect(d.state.rebases).toEqual([asked(43)]);
  });

  test("the asks survive the noticeboard", () => {
    const d = decide(snap({ prs: [doup(42)] }));
    const body = of(d.actions, "noticeboard")[0]!.body;
    expect(parseState(body).rebases).toEqual(d.state.rebases);
  });

  test("a saved state from before rebuilds reads as none asked", () => {
    const body = `<!-- merge-queue-state ${JSON.stringify({ version: 1, lane: null, history: [] })} -->`;
    expect(parseState(body).rebases).toEqual([]);
  });
});

describe("the labels of doup's pull requests", () => {
  test("a doup PR being rebuilt loses its label", () => {
    const d = decide(snap({ prs: [doup(42)], labelled: [42] }));
    expect(of(d.actions, "unlabel").map((_) => _.pr)).toEqual([42]);
  });

  test("a rebuilt, approved doup PR whose checks pass is labelled again, still queued", () => {
    const d = decide(snap({ prs: [doup(42, { mergeable: "MERGEABLE" })], labelled: [] }));
    expect(of(d.actions, "label").map((_) => _.pr)).toEqual([42]);
  });
});

describe("rebuilding GitHub", () => {
  test("describes the rebuild", () => {
    expect(describeAction({ type: "rebase", prs: [42, 43], reason: "#42, #43 conflicts with master" })).toBe(
      "ask doup to rebuild #42, #43 (#42, #43 conflicts with master)",
    );
  });

  test("a dry run only logs it", async () => {
    const ctx = { repo, dryRun: true } as unknown as Parameters<typeof apply>[0];
    const logged = spyOn(console, "log").mockImplementation(() => {});
    try {
      await apply(ctx, { noticeboard: null, defaultBranch: "master" }, [{ type: "rebase", prs: [42], reason: "x" }]);
      expect(logged.mock.calls.map((_) => String(_[0])).some((_) => _.includes("Would ask doup to rebuild #42")))
        .toBe(true);
    } finally {
      logged.mockRestore();
    }
  });
});

describe("doup's own pushes keep its pull requests queued", () => {
  const app = "brad-jones[bot]";

  test("doup rebuilding its PR while it is tested stops the test & wakes the queue, but leaves auto-merge on", () => {
    const actions = decideUnqueue(doup(42), testing(42, { runId: 77 }), push(app));
    expect(actions.map((_) => _.type)).toEqual(["cancel-run", "dispatch"]);
    expect(of(actions, "cancel-run")[0]?.runId).toBe(77);
  });

  test("someone else pushing to a doup PR unqueues it", () => {
    expect(decideUnqueue(doup(42), testing(42), push("brad-jones")).map((_) => _.type)).toEqual([
      "disable-auto-merge",
      "cancel-run",
      "dispatch",
    ]);
  });

  test("the App pushing to a doup branch someone else opened unqueues it", () => {
    const actions = decideUnqueue(doup(42, { author: "brad-jones" }), emptyState(), push(app));
    expect(actions.map((_) => _.type)).toEqual(["disable-auto-merge", "dispatch"]);
  });

  test("the App pushing to another PR it opened unqueues it", () => {
    const actions = decideUnqueue(doup(42, { headRef: "release/next" }), emptyState(), push(app));
    expect(actions.map((_) => _.type)).toEqual(["disable-auto-merge", "dispatch"]);
  });

  test("the App pushing to a fork's doup branch unqueues it", () => {
    const actions = decideUnqueue(doup(42, { headRepository: "someone/fork" }), emptyState(), push(app));
    expect(actions.map((_) => _.type)).toEqual(["disable-auto-merge", "dispatch"]);
  });

  test("an unknown App trusts no push", () => {
    const actions = decideUnqueue(doup(42, { author: "" }), emptyState(), { pusher: "", repo, appLogin: "" });
    expect(actions.map((_) => _.type)).toEqual(["disable-auto-merge", "dispatch"]);
  });

  test("the next tick keeps the rebuilt PR queued, waiting for approval", () => {
    const rebuilt = doup(42, { head: "rebuilt", mergeable: "MERGEABLE", reviewDecision: null });
    const d = decide(snap({ prs: [rebuilt], state: withAsks(asked(42)) }));
    expect(statuses(d.actions)[42]).toBe("pending: waiting for approval");
    expect(d.state.rebases).toEqual([]);
  });
});
