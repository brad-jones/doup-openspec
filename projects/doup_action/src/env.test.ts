import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { buildDoupEnv, hasBotConfigFile, splitArgs } from "./env.ts";

const inputs = { token: "tok" };
const workflowEnv = { GITHUB_REPOSITORY: "acme/app", GITHUB_SERVER_URL: "https://github.com" };

describe("buildDoupEnv", () => {
  test("points doup at the workflow's repo, authenticated with the token", () => {
    const env = buildDoupEnv(inputs, workflowEnv, false);
    expect(env).toMatchObject({
      GITHUB_TOKEN: "tok",
      DOUP_BOT_AUTH__HTTPS__USER: "x-access-token",
      DOUP_BOT_AUTH__HTTPS__PASS: "${env:GITHUB_TOKEN}",
      DOUP_BOT_REPOS__0__ORIGIN: "https://github.com/acme/app.git",
    });
    // Plugins get the token as a secret, so repo configs need not (& by default can't) read it from the env.
    expect(env).not.toHaveProperty("DOUP_BOT_REPO_ENV__0");
  });

  test("offers the token to plugins as the github_token secret for github.com", () => {
    const env = buildDoupEnv(inputs, workflowEnv, false);
    expect(env).toMatchObject({
      DOUP_BOT_SECRETS__GITHUB_TOKEN__VALUE: "${env:GITHUB_TOKEN}",
      DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__0: "api.github.com",
      DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__1: "github.com",
      DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__2: "*.githubusercontent.com",
    });
    expect(env).not.toHaveProperty("DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__3");
  });

  test("uses the server of GitHub Enterprise Server", () => {
    const env = buildDoupEnv(inputs, { ...workflowEnv, GITHUB_SERVER_URL: "https://ghe.example.com" }, false);
    expect(env["DOUP_BOT_REPOS__0__ORIGIN"]).toBe("https://ghe.example.com/acme/app.git");
    expect(env["DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__0"]).toBe("ghe.example.com");
    expect(env).not.toHaveProperty("DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__1");
  });

  test("replaces an existing GITHUB_TOKEN with the token input", () => {
    expect(buildDoupEnv({ token: "app-token" }, { ...workflowEnv, GITHUB_TOKEN: "old" }, false)["GITHUB_TOKEN"])
      .toBe("app-token");
  });

  test("never overrides the auth, secret or repos the user has set", () => {
    const user = {
      ...workflowEnv,
      DOUP_BOT_AUTH__HTTPS__USER: "me",
      DOUP_BOT_AUTH__HTTPS__PASS: "other-token",
      DOUP_BOT_REPOS__0__ORIGIN: "https://github.com/other/repo.git",
      DOUP_BOT_SECRETS__GITHUB_TOKEN__VALUE: "mine",
      DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__0: "api.github.com",
    };
    const env = buildDoupEnv(inputs, user, false);
    expect(env).toMatchObject(user);
    expect(env).not.toHaveProperty("DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__1");
  });

  test("adds no repo when a bot config file or the env gives the repos", () => {
    expect(buildDoupEnv(inputs, workflowEnv, true)).not.toHaveProperty("DOUP_BOT_REPOS__0__ORIGIN");
    const env = buildDoupEnv(inputs, { ...workflowEnv, DOUP_BOT_REPOS__1__ORIGIN: "x" }, false);
    expect(env).not.toHaveProperty("DOUP_BOT_REPOS__0__ORIGIN");
  });

  test("fails outside of a workflow", () => {
    expect(() => buildDoupEnv(inputs, {}, false)).toThrow("must run inside a GitHub Actions workflow");
  });

  test("needs no workflow repo when the repos come from elsewhere", () => {
    expect(() => buildDoupEnv(inputs, {}, true)).not.toThrow();
  });
});

describe("hasBotConfigFile", () => {
  let dir: string;
  beforeEach(() => void (dir = mkdtempSync(path.join(tmpdir(), "doup-action-"))));
  afterEach(() => rmSync(dir, { recursive: true, force: true }));

  test("finds a bot config in the dir or a parent", () => {
    expect(hasBotConfigFile(dir)).toBe(false);
    writeFileSync(path.join(dir, "doupbot.yaml"), "");
    expect(hasBotConfigFile(dir)).toBe(true);
    mkdirSync(path.join(dir, "a/b"), { recursive: true });
    expect(hasBotConfigFile(path.join(dir, "a/b"))).toBe(true);
  });

  test("finds every bot config file name", () => {
    for (const name of ["doupbot.json", "doupbot.yml"]) {
      const sub = mkdtempSync(path.join(dir, "x-"));
      writeFileSync(path.join(sub, name), "");
      expect(hasBotConfigFile(sub)).toBe(true);
    }
  });
});

describe("splitArgs", () => {
  test("splits on whitespace including newlines", () => {
    expect(splitArgs("update --dry-run\n  -v")).toEqual(["update", "--dry-run", "-v"]);
  });

  test("honours quotes & escapes", () => {
    expect(splitArgs(`update --local "my dir"`)).toEqual(["update", "--local", "my dir"]);
    expect(splitArgs(`add "foo bar" 'baz qux' a\\ b ""`)).toEqual(["add", "foo bar", "baz qux", "a b", ""]);
  });

  test("rejects unterminated quotes", () => {
    expect(() => splitArgs(`update "oops`)).toThrow("Unterminated");
  });

  test("is empty for blank input", () => {
    expect(splitArgs("  \n ")).toEqual([]);
  });
});
