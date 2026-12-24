import { describe, expect, test } from "bun:test";
import { pinAction } from "./bump-doup";

const repo = "brad-jones/doup-openspec";
const oldSha = "ce7a91b4487452a87e7299307f873411eb0f5ff5";
const release = { tag: "v0.1.9", sha: "0123456789abcdef0123456789abcdef01234567" };

describe("pinAction", () => {
  test("points every pin of the action at the release", () => {
    const workflow = [
      `      - uses: ${repo}@${oldSha} # v0.1.8`,
      `        uses: ${repo}@${oldSha} # v0.1.8`,
    ].join("\n");
    expect(pinAction(workflow, repo, release)).toBe([
      `      - uses: ${repo}@${release.sha} # v0.1.9`,
      `        uses: ${repo}@${release.sha} # v0.1.9`,
    ].join("\n"));
  });

  test("adds the tag to a pin that has no comment", () => {
    expect(pinAction(`uses: ${repo}@${oldSha}`, repo, release)).toBe(`uses: ${repo}@${release.sha} # v0.1.9`);
  });

  test("leaves other actions alone", () => {
    const other = `uses: actions/create-github-app-token@${oldSha} # v3.5.0`;
    expect(pinAction(`${other}\nuses: ${repo}@${oldSha} # v0.1.8`, repo, release))
      .toBe(`${other}\nuses: ${repo}@${release.sha} # v0.1.9`);
  });

  test("fails when the workflow doesn't pin the action", () => {
    expect(() => pinAction(`uses: ${repo}@v0.1.8`, repo, release)).toThrow("No `uses: brad-jones/doup-openspec@<sha>`");
  });
});
