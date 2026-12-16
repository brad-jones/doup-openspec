import { describe, expect, test } from "bun:test";
import { containsVersion, hostPlatform, isVersionOutput } from "./release";
import { images, imageTags } from "./release-artifacts";

const image = (name: string) => images.find((_) => _.name === name)!;

describe("imageTags", () => {
  test("plugins are also tagged latest", () => {
    expect(imageTags(image("ecosystem-go"), "0.2.0")).toEqual([
      "ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.2.0",
      "ghcr.io/brad-jones/doup-openspec/ecosystem-go:latest",
    ]);
  });

  test("the proxy isn't, as each doup runs the proxy of its own version", () => {
    expect(imageTags(image("proxy"), "0.2.0")).toEqual(["ghcr.io/brad-jones/doup-openspec/proxy:0.2.0"]);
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
