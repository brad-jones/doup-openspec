import { describe, expect, test } from "bun:test";
import {
  approvalBody,
  type Comment,
  decide,
  evaluate,
  giveUp,
  judgeClaude,
  judgeCodex,
  judgeCopilot,
  type Memory,
  refuseConflicts,
  type Review,
  type Snapshot,
  startGrace,
  type Verdict,
} from "./auto-approve";

const head = "d9e187aebb1234567890abcdef1234567890abcd";
const start = 1_000_000;

const snap = (over: Partial<Snapshot> = {}): Snapshot => ({
  head,
  reviewStartedAt: start,
  copilotRequestedAt: start + 60_000,
  comments: [],
  reviews: [],
  codexEyes: [],
  ...over,
});

let nextId = 1;
const comment = (login: string, body: string, createdAt = start + 6000): Comment => ({
  id: nextId++,
  login,
  body,
  createdAt,
});
const trigger = (createdAt = start + 5000) => comment("brad-jones", "@codex review", createdAt);
const codexBot = "chatgpt-codex-connector[bot]";
const state = (over: { sha?: string; findings?: boolean; status?: string } = {}) =>
  `<!-- codex-pull-request-review-summary -->\n<!-- codex-review-state:v1 ${
    JSON.stringify({
      code_review: {
        commit_sha: over.sha ?? head,
        has_any_findings: over.findings ?? false,
        status: over.status ?? "completed",
      },
    })
  } -->`;
const copilot = (body: string, commitId = head): Review => ({
  login: "copilot-pull-request-reviewer[bot]",
  body,
  commitId,
});

describe("judgeClaude", () => {
  test("is happy on `No open issues`, with concerns on anything else", () => {
    const happy = comment("claude[bot]", "<!-- claude-caveman-review -->\n### 🟢 No open issues\n\nFine.");
    expect(judgeClaude(snap({ comments: [happy] })).status).toBe("happy");
    const open = comment("claude[bot]", "<!-- claude-caveman-review -->\n### 🟡 Changes recommended\n\nHm.");
    expect(judgeClaude(snap({ comments: [open] })).status).toBe("concerns");
  });

  test("reads a heading written in HTML, as well as Markdown", () => {
    const happy = comment(
      "claude[bot]",
      "<!-- claude-caveman-review -->\n<h3>🟢 No open issues</h3>\n\n<details>\n<summary>Notes</summary>\n\nFine.\n</details>",
    );
    expect(judgeClaude(snap({ comments: [happy] }))).toEqual({
      reviewer: "Claude",
      status: "happy",
      note: "🟢 No open issues",
    });
    const strong = comment(
      "claude[bot]",
      "<!-- claude-caveman-review -->\n<h3><strong>🟢 No open issues</strong></h3>",
    );
    expect(judgeClaude(snap({ comments: [strong] })).status).toBe("happy");
    const open = comment("claude[bot]", '<!-- claude-caveman-review -->\n<h3 dir="auto">🟡 Changes recommended</h3>');
    expect(judgeClaude(snap({ comments: [open] }))).toEqual({
      reviewer: "Claude",
      status: "concerns",
      note: "🟡 Changes recommended",
    });
  });

  test("with no heading at all, has concerns", () => {
    const bare = comment("claude[bot]", "<!-- claude-caveman-review -->\nNo open issues.");
    expect(judgeClaude(snap({ comments: [bare] }))).toEqual({
      reviewer: "Claude",
      status: "concerns",
      note: "no summary heading",
    });
  });

  test("only counts the newest summary, from after the review job started", () => {
    const old = comment("claude[bot]", "<!-- claude-caveman-review -->\n### 🟢 No open issues", start - 1);
    expect(judgeClaude(snap({ comments: [old] })).status).toBe("absent");
    const newer = comment("claude[bot]", "<!-- claude-caveman-review -->\n### 🔴 Changes required");
    const happy = comment("claude[bot]", "<!-- claude-caveman-review -->\n### 🟢 No open issues");
    expect(judgeClaude(snap({ comments: [newer, happy] })).status).toBe("happy");
    expect(judgeClaude(snap({ comments: [happy, newer] })).status).toBe("concerns");
  });

  test("ignores anyone else's comments", () => {
    const fake = comment("someone", "<!-- claude-caveman-review -->\n### 🟢 No open issues");
    expect(judgeClaude(snap({ comments: [fake] })).status).toBe("absent");
  });
});

describe("judgeCopilot", () => {
  test("reads the review of the head commit", () => {
    const happy = copilot("<!-- ccr-overview-v2 -->\n\n### 🟢 Approval recommended\n\nNo open issues.");
    expect(judgeCopilot(snap({ reviews: [happy] }), start).status).toBe("happy");
    expect(judgeCopilot(snap({ reviews: [copilot("### 🟡 Changes recommended")] }), start).status).toBe("concerns");
  });

  test("ignores reviews of older commits, & is absent when it was unable to review", () => {
    const old = copilot("### 🟢 Approval recommended", "0".repeat(40));
    expect(judgeCopilot(snap({ reviews: [old] }), start + 60_000).status).toBe("pending");
    const quota = copilot("Copilot was unable to review this pull request because the user has insufficient quota.");
    expect(judgeCopilot(snap({ reviews: [quota] }), start).status).toBe("absent");
  });

  test("with no run, waits only the grace period after it was asked", () => {
    const s = snap();
    expect(judgeCopilot(s, s.copilotRequestedAt + startGrace - 1).status).toBe("pending");
    expect(judgeCopilot(s, s.copilotRequestedAt + startGrace).status).toBe("absent");
  });

  test("the grace period can be changed", () => {
    const s = snap();
    expect(judgeCopilot(s, s.copilotRequestedAt + 10_000, 10_000).status).toBe(
      "absent",
    );
    expect(judgeCopilot(s, s.copilotRequestedAt + 10_000, 60_000).status).toBe(
      "pending",
    );
    const t = trigger();
    const c = snap({ comments: [t] });
    expect(judgeCodex(c, t.createdAt + 10_000, {}, 10_000).status).toBe("absent");
    expect(judgeCodex(c, t.createdAt + 10_000, {}, 60_000).status).toBe("pending");
  });

  test("follows its run", () => {
    const at = (copilotRun: Snapshot["copilotRun"], now: number) => judgeCopilot(snap({ copilotRun }), now).status;
    const far = start + 10 * 60_000;
    expect(at({ status: "in_progress", conclusion: null, updatedAt: start }, far)).toBe("pending");
    expect(at({ status: "completed", conclusion: "cancelled", updatedAt: start }, far)).toBe("absent");
    expect(at({ status: "completed", conclusion: "success", updatedAt: far }, far + 1000)).toBe("pending");
    expect(at({ status: "completed", conclusion: "success", updatedAt: far }, far + startGrace)).toBe("absent");
  });
});

describe("judgeCodex", () => {
  test("is absent when it was never asked", () => {
    expect(judgeCodex(snap(), start, {}).status).toBe("absent");
    const before = trigger(start - 1);
    expect(judgeCodex(snap({ comments: [before] }), start, {}).status).toBe("absent");
  });

  test("reads its state comment for the head commit", () => {
    const happy = snap({ comments: [trigger(), comment(codexBot, state())] });
    expect(judgeCodex(happy, start, {}).status).toBe("happy");
    const found = snap({ comments: [trigger(), comment(codexBot, state({ findings: true }))] });
    expect(judgeCodex(found, start, {}).status).toBe("concerns");
  });

  test("a state for another commit, or still in progress, is not a result", () => {
    const old = snap({ comments: [trigger(), comment(codexBot, state({ sha: "1".repeat(40) }))] });
    expect(judgeCodex(old, start + 1000, {}).status).toBe("pending");
    const running = snap({ comments: [trigger(), comment(codexBot, state({ status: "in_progress" }))] });
    expect(judgeCodex(running, start + 1000, {}).status).toBe("pending");
  });

  test("falls back on the receipt of a clean review", () => {
    const receipt = comment(
      codexBot,
      "<!-- codex-review-receipt:v1 -->\n\nCodex Review: Didn't find any major issues. Keep them coming!\n\n**Reviewed commit:** `d9e187aebb`",
    );
    const v = judgeCodex(snap({ comments: [trigger(), receipt] }), start, {});
    expect(v.status).toBe("happy");
    expect(v.note).toContain("Didn't find any major issues");
  });

  test("gives up on a reviewer that never reacts, but keeps waiting for one that did, even if the 👀 is gone", () => {
    const t = trigger();
    const s = snap({ comments: [t] });
    expect(judgeCodex(s, t.createdAt + startGrace - 1, {}).status).toBe("pending");
    expect(judgeCodex(s, t.createdAt + startGrace, {}).status).toBe("absent");

    const memory: Memory = {};
    const eyes = snap({ comments: [t], codexEyes: [codexBot] });
    const seen = t.createdAt + 10 * startGrace;
    expect(judgeCodex(eyes, seen, memory).status).toBe("pending");
    // Codex removes the reaction after posting, but until it has posted, it is still being waited for.
    expect(judgeCodex(s, seen + 60 * startGrace, memory).status).toBe("pending");
  });

  test("is absent when Codex says it has no account", () => {
    const reply = comment(
      codexBot,
      "To use Codex here, [create a Codex account and connect to github](https://x).",
      start + 6000,
    );
    expect(judgeCodex(snap({ comments: [trigger(), reply] }), start, {}).status).toBe("absent");
  });
});

describe("decide", () => {
  const v = (reviewer: Verdict["reviewer"], status: Verdict["status"]): Verdict => ({ reviewer, status, note: "n" });
  const thread = { path: "a.go", line: 1 };

  test("approves when every reviewer that landed is happy, even if one never came", () => {
    expect(decide([v("Claude", "happy"), v("Copilot", "absent"), v("Codex", "happy")], []).approve).toBe(true);
    expect(decide([v("Claude", "happy"), v("Copilot", "absent"), v("Codex", "absent")], []).approve).toBe(true);
  });

  test("never approves over an open thread, a concern or no reviews at all", () => {
    const happy = [v("Claude", "happy"), v("Copilot", "happy"), v("Codex", "happy")];
    expect(decide(happy, [thread]).result).toBe("unresolved-threads");
    expect(decide([v("Claude", "happy"), v("Copilot", "concerns"), v("Codex", "happy")], []).result).toBe(
      "concerns:Copilot",
    );
    expect(decide([v("Claude", "absent"), v("Copilot", "absent"), v("Codex", "absent")], []).result).toBe("no-reviews");
  });
});

describe("evaluate & giveUp", () => {
  test("pending reviewers become absent at the deadline", () => {
    const s = snap({
      comments: [trigger(), comment("claude[bot]", "<!-- claude-caveman-review -->\n### 🟢 No open issues")],
    });
    const verdicts = evaluate(s, s.copilotRequestedAt, {});
    expect(verdicts.map((_) => _.status)).toEqual(["happy", "pending", "pending"]);
    expect(giveUp(verdicts).map((_) => _.status)).toEqual(["happy", "absent", "absent"]);
  });

  test("the approval body lists each reviewer", () => {
    const body = approvalBody([
      { reviewer: "Claude", status: "happy", note: "🟢 No open issues" },
      { reviewer: "Copilot", status: "absent", note: "never started a review" },
    ]);
    expect(body).toContain("- Claude: 🟢 No open issues");
    expect(body).toContain("- Copilot: no review, never started a review");
  });
});

describe("refuseConflicts", () => {
  const approved = { approve: true, result: "approved", reason: "Every review that landed is happy." };

  test("doesn't approve a PR that conflicts with its base", () => {
    const decision = refuseConflicts(approved, { result: "conflicting", base: "master" });
    expect(decision.approve).toBe(false);
    expect(decision.result).toBe("conflicting");
    expect(decision.reason).toContain("Rebase it onto `origin/master`");
  });

  test("still approves a mergeable PR", () => {
    expect(refuseConflicts(approved, { result: "mergeable", base: "master" })).toEqual(approved);
  });

  test("doesn't approve when GitHub can't say whether it can merge", () => {
    const decision = refuseConflicts(approved, { result: "undetermined", base: "master" });
    expect(decision.approve).toBe(false);
    expect(decision.result).toBe("undetermined");
  });

  test("leaves a decision not to approve alone", () => {
    const concerns = { approve: false, result: "concerns:Claude", reason: "Claude still has concerns." };
    expect(refuseConflicts(concerns, { result: "conflicting", base: "master" })).toEqual(concerns);
  });
});
