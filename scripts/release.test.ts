import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { mkdir, mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { banner } from "../projects/doup_action/scripts/build";
import { containsVersion, hostPlatform, isVersionOutput, verifyAction } from "./release";
import { actionBanner, actionBundle, actionManifest, actionSource, images, imageTags } from "./release-artifacts";

const image = (name: string) => images.find((_) => _.name === name)!;

describe("imageTags", () => {
  test("images are also tagged latest", () => {
    expect(imageTags(image("ecosystem-go"), "0.2.0")).toEqual([
      "ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.2.0",
      "ghcr.io/brad-jones/doup-openspec/ecosystem-go:latest",
    ]);
  });

  test("the proxy is too", () => {
    expect(imageTags(image("proxy"), "0.2.0")).toEqual([
      "ghcr.io/brad-jones/doup-openspec/proxy:0.2.0",
      "ghcr.io/brad-jones/doup-openspec/proxy:latest",
    ]);
  });
});

describe("version checks", () => {
  test("doup must report exactly the version", () => {
    expect(isVersionOutput("doup version 0.2.0\n", "0.2.0")).toBe(true);
    expect(isVersionOutput("doup version 0.0.0-dev\n", "0.2.0")).toBe(false);
    expect(isVersionOutput("doup version 0.2.0-rc.1\n", "0.2.0")).toBe(false);
  });

  test("a binary must hold the version's bytes", () => {
    const binary = new TextEncoder().encode("\x00runtime.main0.2.0doup-ecosystem-go/\x00");
    expect(containsVersion(binary, "0.2.0")).toBe(true);
    expect(containsVersion(binary, "0.3.0")).toBe(false);
  });
});

describe("hostPlatform", () => {
  test("maps node's names to the archives'", () => {
    expect(hostPlatform("linux", "x64")).toEqual({ os: "linux", arch: "amd64" });
    expect(hostPlatform("win32", "arm64")).toEqual({ os: "windows", arch: "arm64" });
    expect(hostPlatform("freebsd", "x64")).toBeUndefined();
  });
});

describe("verifyAction", () => {
  let repo: string;
  const source = "name: Doup\n";
  beforeEach(async () => {
    repo = await mkdtemp(path.join(tmpdir(), "doup-release-"));
    await mkdir(path.join(repo, path.dirname(actionBundle)), { recursive: true });
    await Bun.write(path.join(repo, actionSource), source);
  });
  afterEach(() => rm(repo, { recursive: true, force: true }));

  const commit = async (files: Record<string, string>) => {
    for (const [file, content] of Object.entries(files)) await Bun.write(path.join(repo, file), content);
  };

  test("passes when the commit holds the action built with the version", async () => {
    await commit({ [actionManifest]: source, [actionBundle]: `${actionBanner("0.2.0")}\nimport x;\n` });
    await verifyAction(repo, "0.2.0");
  });

  test("fails when the commit doesn't hold the action", async () => {
    await commit({ [actionManifest]: source });
    await expect(verifyAction(repo, "0.2.0")).rejects.toThrow(`doesn't hold ${actionBundle}`);
    await rm(path.join(repo, actionManifest));
    await commit({ [actionBundle]: `${actionBanner("0.2.0")}\n` });
    await expect(verifyAction(repo, "0.2.0")).rejects.toThrow(`doesn't hold ${actionManifest}`);
  });

  test("fails when the root action.yml isn't a copy of its source", async () => {
    await commit({ [actionManifest]: "name: Stale\n", [actionBundle]: `${actionBanner("0.2.0")}\n` });
    await expect(verifyAction(repo, "0.2.0")).rejects.toThrow(`isn't a copy of ${actionSource}`);
  });

  test("fails when the action was built with another version", async () => {
    await commit({ [actionManifest]: source, [actionBundle]: `${actionBanner("0.1.1")}\n` });
    await expect(verifyAction(repo, "0.2.0")).rejects.toThrow("wasn't built with version 0.2.0");
  });

  test("checks the banner the action's build writes", () => {
    expect(actionBanner("0.2.0")).toBe(banner("0.2.0"));
  });
});
