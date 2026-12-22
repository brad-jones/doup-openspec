import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { mkdir, mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { banner } from "../projects/doup_action/scripts/build";
import { attestImage } from "./attest";
import { containsVersion, hostPlatform, isVersionOutput, readDigest, verifyAction } from "./release";
import {
  actionBanner,
  actionBundle,
  actionManifest,
  actionSource,
  dependencyArgs,
  digestRef,
  images,
  imageTags,
  nextImageRef,
  proxy,
} from "./release-artifacts";

const image = (name: string) => images.find((_) => _.name === name)!;

describe("attestImage", () => {
  test("rejects a subject that isn't a digest", async () => {
    await expect(attestImage({ name: "ghcr.io/x/y", digest: "latest", token: "t" })).rejects.toThrow(
      "isn't an image digest",
    );
  });
});

describe("imageTags", () => {
  test("images are also tagged latest", () => {
    expect(imageTags(image("ecosystem-go"), "0.2.0")).toEqual([
      "ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.2.0",
      "ghcr.io/brad-jones/doup-openspec/ecosystem-go:latest",
    ]);
  });

  test("the GitHub notes plugin is published like the other plugins", () => {
    expect(imageTags(image("notes-github"), "0.2.0")).toEqual([
      "ghcr.io/brad-jones/doup-openspec/notes-github:0.2.0",
      "ghcr.io/brad-jones/doup-openspec/notes-github:latest",
    ]);
    expect(image("notes-github")).toMatchObject({
      project: "doup_plugins/notes/github",
      binary: "doup_notes_github",
      prebuilt: false,
    });
  });

  test("the Cargo ecosystem plugin is too", () => {
    expect(imageTags(image("ecosystem-cargo"), "0.2.0")).toEqual([
      "ghcr.io/brad-jones/doup-openspec/ecosystem-cargo:0.2.0",
      "ghcr.io/brad-jones/doup-openspec/ecosystem-cargo:latest",
    ]);
    expect(image("ecosystem-cargo")).toMatchObject({
      project: "doup_plugins/ecosystem/cargo",
      binary: "doup_ecosystem_cargo",
      prebuilt: false,
    });
  });

  test("the proxy is too", () => {
    expect(imageTags(image("proxy"), "0.2.0")).toEqual([
      "ghcr.io/brad-jones/doup-openspec/proxy:0.2.0",
      "ghcr.io/brad-jones/doup-openspec/proxy:latest",
    ]);
  });
});

describe("dependencyArgs", () => {
  const digest = `sha256:${"cd34".repeat(16)}`;

  test("the Go ecosystem plugin declares the notes plugin by the digest it was pushed as", () => {
    expect(dependencyArgs(image("ecosystem-go"), (name) => (name === "notes-github" ? digest : "wrong"))).toEqual({
      NOTES_GITHUB: `github@${digest}`,
    });
  });

  test("a namespace other than the official one is named in full", () => {
    expect(dependencyArgs(image("ecosystem-go"), () => digest, "registry.example/doup")).toEqual({
      NOTES_GITHUB: `registry.example/doup/notes-github@${digest}`,
    });
  });

  test("the doup ecosystem plugin declares it too", () => {
    expect(dependencyArgs(image("ecosystem-doup"), () => digest)).toEqual({ NOTES_GITHUB: `github@${digest}` });
    expect(imageTags(image("ecosystem-doup"), "0.2.0")).toEqual([
      "ghcr.io/brad-jones/doup-openspec/ecosystem-doup:0.2.0",
      "ghcr.io/brad-jones/doup-openspec/ecosystem-doup:latest",
    ]);
  });

  test("the Cargo ecosystem plugin declares it too", () => {
    expect(dependencyArgs(image("ecosystem-cargo"), () => digest)).toEqual({ NOTES_GITHUB: `github@${digest}` });
  });

  test("the JavaScript ecosystem plugin declares the same notes plugin", () => {
    expect(dependencyArgs(image("ecosystem-javascript"), () => digest)).toEqual({ NOTES_GITHUB: `github@${digest}` });
    expect(imageTags(image("ecosystem-javascript"), "0.2.0")).toEqual([
      "ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.2.0",
      "ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:latest",
    ]);
  });

  test("images without dependencies have no arguments", () => {
    expect(dependencyArgs(image("notes-github"), () => digest)).toEqual({});
  });

  test("every image comes after the images it depends on", () => {
    const names: string[] = images.map((_) => _.name);
    for (const _ of images) {
      for (const dependency of _.dependencies) {
        expect(names.indexOf(dependency.image)).toBeGreaterThanOrEqual(0);
        expect(names.indexOf(dependency.image)).toBeLessThan(names.indexOf(_.name));
      }
    }
  });
});

describe("the proxy image", () => {
  const digest = `sha256:${"ab12".repeat(16)}`;

  test("is pushed as next, then pinned by digest", () => {
    expect(nextImageRef(proxy)).toBe("ghcr.io/brad-jones/doup-openspec/proxy:next");
    expect(digestRef(proxy, digest)).toBe(`ghcr.io/brad-jones/doup-openspec/proxy@${digest}`);
  });

  test("is the only image a release doesn't build", () => {
    expect(images.filter((_) => _.prebuilt).map((_) => _.name)).toEqual(["proxy"]);
  });

  test("the digest file holds a digest", () => {
    expect(readDigest(`${digest}\n`)).toBe(digest);
    expect(() => readDigest("")).toThrow("isn't an image digest");
    expect(() => readDigest("sha256:abc")).toThrow("isn't an image digest");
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
