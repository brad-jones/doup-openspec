import { describe, expect, test } from "bun:test";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { main, type MainDeps } from "./main.ts";

// Fakes every call the action makes, recording them in order.
function fakeDeps(inputs: Record<string, string>, exitCode = 0, overrides: Partial<MainDeps> = {}) {
  const calls: string[] = [];
  const runs: { command: string; args: string[]; env: NodeJS.ProcessEnv }[] = [];
  const deps: MainDeps = {
    bakedVersion: "0.2.0",
    env: { GITHUB_REPOSITORY: "acme/app", GITHUB_SERVER_URL: "https://github.com" },
    cwd: mkdtempSync(path.join(tmpdir(), "doup-action-")),
    getInput: (name) => inputs[name] ?? "",
    setSecret: (secret) => void calls.push(`setSecret ${secret}`),
    setFailed: (message) => void calls.push(`setFailed ${message}`),
    info: () => {},
    target: () => "linux-amd64",
    install: async (version, target, token) => (calls.push(`install ${version} ${target} ${token}`), "/cache/doup"),
    run: async (command, args, env) => {
      calls.push(`run ${command} ${args.join(" ")}`);
      runs.push({ command, args, env });
      return exitCode;
    },
    ...overrides,
  };
  return { deps, calls, runs };
}

const defaults = { token: "tok", args: "update", version: "" };

describe("main", () => {
  test("masks the token, installs the action's own doup & runs it with doup's env", async () => {
    const { deps, calls, runs } = fakeDeps(defaults);
    await main(deps);
    expect(calls).toEqual([
      "setSecret tok",
      "install 0.2.0 linux-amd64 tok",
      "run /cache/doup/doup update",
    ]);
    expect(runs[0]!.env).toMatchObject({
      GITHUB_TOKEN: "tok",
      DOUP_BOT_REPOS__0__ORIGIN: "https://github.com/acme/app.git",
    });
  });

  test("runs doup with the args split into arguments", async () => {
    const { deps, runs } = fakeDeps({ ...defaults, args: "update --dry-run" });
    await main(deps);
    expect(runs[0]!.args).toEqual(["update", "--dry-run"]);
  });

  test("rebases one pull request of the workflow's repo", async () => {
    const { deps, runs } = fakeDeps({ ...defaults, args: "rebase https://github.com/acme/app/pull/42" });
    await main(deps);
    expect(runs[0]!.args).toEqual(["rebase", "https://github.com/acme/app/pull/42"]);
    expect(runs[0]!.env).toMatchObject({ DOUP_BOT_REPOS__0__ORIGIN: "https://github.com/acme/app.git" });
  });

  test("installs the doup of the version input", async () => {
    const { deps, calls } = fakeDeps({ ...defaults, version: "v0.1.1" });
    await main(deps);
    expect(calls).toContain("install 0.1.1 linux-amd64 tok");
  });

  test("fails the step when doup fails", async () => {
    const { deps, calls } = fakeDeps(defaults, 1);
    await main(deps);
    expect(calls.at(-1)).toBe("setFailed doup exited with code 1");
  });

  test("fails without installing or running doup when the args are empty", async () => {
    const { deps, calls } = fakeDeps({ ...defaults, args: "  " });
    await main(deps);
    expect(calls).toEqual(["setSecret tok", "setFailed The args input must not be empty."]);
  });

  test("fails before downloading anything on an unsupported runner", async () => {
    const { deps, calls } = fakeDeps(defaults, 0, {
      target: () => {
        throw new Error("The doup action only supports Linux runners, not macOS.");
      },
    });
    await main(deps);
    expect(calls).toEqual(["setSecret tok", "setFailed The doup action only supports Linux runners, not macOS."]);
  });

  test("fails without a version when the action isn't part of a release", async () => {
    const { deps, calls } = fakeDeps(defaults, 0, { bakedVersion: "0.0.0-dev" });
    await main(deps);
    expect(calls.filter((_) => _.startsWith("install"))).toEqual([]);
    expect(calls.at(-1)).toContain("set the version input");
  });
});
