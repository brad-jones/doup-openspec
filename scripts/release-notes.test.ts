import { describe, expect, test } from "bun:test";
import {
  changelogEntry,
  communiqueArgs,
  type Draft,
  draftReleaseNotes,
  finishDraft,
  parseDraft,
  resolveGithubToken,
  setHeadingLevels,
  tail,
} from "./release-notes";

const o = { version: "0.2.0", last: "0.1.8", repo: "o/r" };

const draft = (overrides: Partial<Draft> = {}): Draft => ({
  repo: "o/r",
  previous_ref: "v0.1.8",
  release_body: "doup can now limit its pull requests.\n\n## Added\n\n- `pull_requests.max_open` in `doup.yaml`.",
  changelog: "## Added\n\n- Limit how many pull requests doup opens.",
  ...overrides,
});

describe("communiqueArgs", () => {
  test("drafts HEAD from the last release, without publishing", () => {
    expect(communiqueArgs({ last: "0.1.8", draftFile: "d.json", reportFile: "r.md" })).toEqual([
      "generate",
      "HEAD",
      "v0.1.8",
      "--draft",
      "d.json",
      "--review-report",
      "r.md",
      "--tag-pattern",
      "v[0-9]*",
    ]);
  });

  test("leaves the baseline to communique for a first release, & passes a model", () => {
    const args = communiqueArgs({ last: "0.0.0", draftFile: "d.json", reportFile: "r.md", model: "claude-sonnet-5-6" });
    expect(args.slice(0, 3)).toEqual(["generate", "HEAD", "--draft"]);
    expect(args.slice(-2)).toEqual(["--model", "claude-sonnet-5-6"]);
  });
});

describe("parseDraft", () => {
  test("reads the fields we use from communique's draft", () => {
    expect(parseDraft({ ...draft(), schema_version: 1, tag: "HEAD", release_title: "x" }, "0.1.8")).toEqual(draft());
  });

  test("refuses a draft without its body", () => {
    const { release_body: _, ...rest } = draft();
    expect(() => parseDraft(rest, "0.1.8")).toThrow();
  });

  test("refuses a draft of another range", () => {
    expect(() => parseDraft(draft({ previous_ref: "v0.1.7" }), "0.1.8")).toThrow(
      /v0\.1\.7, not the last release v0\.1\.8/,
    );
  });

  test("accepts any start for a first release", () => {
    expect(parseDraft(draft({ previous_ref: "ce7a91b" }), "0.0.0").previous_ref).toBe("ce7a91b");
  });
});

describe("resolveGithubToken", () => {
  const gh = async () => "from-gh";

  test("prefers COMMUNIQUE_GITHUB_TOKEN, then GITHUB_TOKEN, then gh", async () => {
    expect(await resolveGithubToken({ COMMUNIQUE_GITHUB_TOKEN: "ro", GITHUB_TOKEN: "app" }, gh)).toBe("ro");
    expect(await resolveGithubToken({ GITHUB_TOKEN: "app" }, gh)).toBe("app");
    expect(await resolveGithubToken({}, gh)).toBe("from-gh");
  });

  test("fails with no token at all", async () => {
    await expect(resolveGithubToken({}, async () => "")).rejects.toThrow(/No GitHub token/);
    await expect(resolveGithubToken({}, async () => Promise.reject(new Error("not logged in")))).rejects.toThrow(
      /No GitHub token/,
    );
  });
});

describe("draftReleaseNotes", () => {
  test("fails without OPENCODE_API_KEY before running communique", async () => {
    await expect(draftReleaseNotes({ last: "0.1.8", env: { GITHUB_TOKEN: "t" }, cwd: "/nonexistent" })).rejects.toThrow(
      "OPENCODE_API_KEY is not set.",
    );
  });
});

describe("finishDraft", () => {
  test("appends its own Full Changelog link", () => {
    const { notes } = finishDraft(draft(), o);
    expect(notes).toEndWith("\n\n**Full Changelog**: https://github.com/o/r/compare/v0.1.8...v0.2.0");
  });

  test("replaces the model's Full Changelog link, whatever its target", () => {
    for (const target of ["HEAD", "master"]) {
      const body = `${draft().release_body}\n\n**Full Changelog**: https://github.com/o/r/compare/v0.1.8...${target}`;
      const { notes } = finishDraft(draft({ release_body: body }), o);
      expect(notes.match(/Full Changelog/g)).toHaveLength(1);
      expect(notes).not.toContain(`...${target}`);
      expect(notes).toEndWith("compare/v0.1.8...v0.2.0");
    }
  });

  test("points other compare links at the release's tag", () => {
    const changelog = "## Fixed\n\n- See [the diff](https://github.com/o/r/compare/v0.1.8...HEAD).";
    expect(finishDraft(draft({ changelog }), o).entry).toContain("(https://github.com/o/r/compare/v0.1.8...v0.2.0)");
  });

  test("adds no link for a first release", () => {
    const { notes } = finishDraft(draft(), { ...o, last: "0.0.0" });
    expect(notes).not.toContain("Full Changelog");
  });

  test("sets the entry's headings to ###", () => {
    expect(finishDraft(draft(), o).entry).toBe("### Added\n\n- Limit how many pull requests doup opens.");
  });

  test("refuses a section outside Keep a Changelog's categories in the entry", () => {
    const changelog = "## Breaking Changes\n\n- `foo` is now `bar`.\n\n## Added\n\n- x";
    expect(() => finishDraft(draft({ changelog }), o)).toThrow(/"Breaking Changes" section/);
  });

  test("allows other sections in the notes", () => {
    const body = "Summary.\n\n## Breaking Changes\n\n- `foo` is now `bar`.\n\n## New Contributors\n\n- @someone";
    expect(finishDraft(draft({ release_body: body }), o).notes).toContain("## Breaking Changes");
  });

  test("refuses an empty body or an entry without items", () => {
    expect(() => finishDraft(draft({ release_body: "  " }), o)).toThrow(/no release notes/);
    expect(() => finishDraft(draft({ changelog: "## Added\n" }), o)).toThrow(/has no items/);
  });

  test("refuses a doup-release marker in the notes or the entry", () => {
    const marker = "<!-- doup-release run-id=1 version=0.2.0 -->";
    expect(() => finishDraft(draft({ release_body: `notes\n${marker}` }), o)).toThrow(/marker/);
    const section = "<!-- doup-release-artifacts:start -->";
    expect(() => finishDraft(draft({ changelog: `## Added\n\n- x ${section}` }), o)).toThrow(/marker/);
  });

  test("passes a release with no user-facing changes", () => {
    const finished = finishDraft(
      draft({
        release_body: "This release has no user-facing changes.",
        changelog: "## Changed\n- No user-facing changes.",
      }),
      o,
    );
    expect(finished.entry).toBe("### Changed\n- No user-facing changes.");
  });
});

describe("changelogEntry", () => {
  test("heads the entry with its version, comparison & date", () => {
    expect(changelogEntry({ ...o, date: "2026-12-24", body: "### Added\n\n- x" })).toBe(
      "## [v0.2.0](https://github.com/o/r/compare/v0.1.8...v0.2.0) (2026-12-24)\n\n### Added\n\n- x\n",
    );
  });

  test("has no link for a first release", () => {
    expect(changelogEntry({ ...o, last: "0.0.0", date: "2026-12-24", body: "#### Added\n\n* x" })).toBe(
      "## v0.2.0 (2026-12-24)\n\n### Added\n\n* x\n",
    );
  });
});

describe("finishDraft's other checks", () => {
  test("refuses a notes section named after a commit type", () => {
    for (const name of ["Features", "Bug Fixes", "Chores", "feat"]) {
      const body = `Summary.\n\n## ${name}\n\n- x`;
      expect(() => finishDraft(draft({ release_body: body }), o)).toThrow(
        `"${name}" section, named after a commit type`,
      );
    }
  });

  test("reads a category or commit type past the emoji around it", () => {
    const changelog = "## ✨ Added\n\n- x\n\n## 🐛 Fixed:\n\n- y";
    expect(finishDraft(draft({ changelog }), o).entry).toBe("### ✨ Added\n\n- x\n\n### 🐛 Fixed:\n\n- y");
    expect(() => finishDraft(draft({ changelog: "## 🚀 Highlights\n\n- x" }), o)).toThrow(/"Highlights" section/);
    const body = "Summary 🎉\n\n## 🐛 Bug Fixes\n\n- x";
    expect(() => finishDraft(draft({ release_body: body }), o)).toThrow(
      /"Bug Fixes" section, named after a commit type/,
    );
  });

  test("leaves headings inside code fences alone", () => {
    const changelog = "## Added\n\n- Run it:\n\n  ```sh\n  # a comment\n  doup lock\n  ```";
    const { entry } = finishDraft(draft({ changelog }), o);
    expect(entry).toContain("  # a comment");
    expect(entry).toStartWith("### Added");
  });
});

test("setHeadingLevels leaves non headings alone", () => {
  expect(setHeadingLevels("#### Added\n\n* a #2\n## Fixed")).toBe("### Added\n\n* a #2\n### Fixed");
});

test("tail keeps the end of a long text", () => {
  expect(tail("abcdef", 3)).toBe("...def");
  expect(tail("abc", 3)).toBe("abc");
});
