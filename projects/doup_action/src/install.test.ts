import { describe, expect, test } from "bun:test";
import { downloadUrl, type Exec, type InstallDeps, installDoup, verifyProvenance } from "./install.ts";

// Fakes every call installing makes, recording them in order.
function fakeDeps(overrides: Partial<InstallDeps> = {}) {
  const calls: string[] = [];
  const deps: InstallDeps = {
    find: () => "",
    downloadTool: async (url) => (calls.push(`download ${url}`), "/tmp/archive"),
    verify: async (archive) => void calls.push(`verify ${archive}`),
    extractTar: async (archive) => (calls.push(`extract ${archive}`), "/tmp/extracted"),
    cacheDir: async (
      dir,
      tool,
      version,
      arch,
    ) => (calls.push(`cache ${dir} ${tool} ${version} ${arch}`), "/cache/doup"),
    addPath: (dir) => void calls.push(`addPath ${dir}`),
    info: () => {},
    ...overrides,
  };
  return { deps, calls };
}

describe("downloadUrl", () => {
  test("is the archive for the runner from the version's release", () => {
    expect(downloadUrl("0.2.0", "linux-amd64")).toBe(
      "https://github.com/brad-jones/doup-openspec/releases/download/v0.2.0/doup-linux-amd64.tar.gz",
    );
  });
});

describe("installDoup", () => {
  test("downloads, verifies, extracts & caches, then adds doup to the PATH", async () => {
    const { deps, calls } = fakeDeps();
    expect(await installDoup("0.2.0", "linux-amd64", "tok", deps)).toBe("/cache/doup");
    expect(calls).toEqual([
      `download ${downloadUrl("0.2.0", "linux-amd64")}`,
      "verify /tmp/archive",
      "extract /tmp/archive",
      "cache /tmp/extracted doup 0.2.0 linux-amd64",
      "addPath /cache/doup",
    ]);
  });

  test("names the version & archive it couldn't download", async () => {
    const { deps, calls } = fakeDeps({
      downloadTool: async () => {
        throw new Error("Unexpected HTTP response: 404");
      },
    });
    const install = installDoup("9.9.9", "linux-arm64", "tok", deps);
    await expect(install).rejects.toThrow(`Couldn't download doup 9.9.9 from ${downloadUrl("9.9.9", "linux-arm64")}`);
    await expect(install).rejects.toThrow("404");
    expect(calls).toEqual([]);
  });

  test("runs a cached doup without downloading or verifying it", async () => {
    const { deps, calls } = fakeDeps({ find: (tool, version, arch) => `/cache/${tool}/${version}/${arch}` });
    expect(await installDoup("0.2.0", "linux-amd64", "tok", deps)).toBe("/cache/doup/0.2.0/linux-amd64");
    expect(calls).toEqual(["addPath /cache/doup/0.2.0/linux-amd64"]);
  });

  test("neither extracts nor caches an archive that fails verification", async () => {
    const { deps, calls } = fakeDeps({
      verify: async () => {
        throw new Error("provenance couldn't be verified");
      },
    });
    await expect(installDoup("0.2.0", "linux-amd64", "tok", deps)).rejects.toThrow("provenance couldn't be verified");
    expect(calls).toEqual([`download ${downloadUrl("0.2.0", "linux-amd64")}`]);
  });
});

describe("verifyProvenance", () => {
  // Fakes gh, recording how it was run.
  function fakeGh(result: number | Error) {
    const runs: { command: string; args: string[]; env: NodeJS.ProcessEnv }[] = [];
    const run: Exec = async (command, args, env) => {
      runs.push({ command, args, env });
      if (result instanceof Error) throw result;
      return result;
    };
    return { run, runs };
  }

  test("verifies the archive was built by doup's repository on github.com", async () => {
    const { run, runs } = fakeGh(0);
    await verifyProvenance("/tmp/archive", "tok", { PATH: "/bin" }, run);
    expect(runs).toHaveLength(1);
    expect(runs[0]!.command).toBe("gh");
    expect(runs[0]!.args).toEqual(["attestation", "verify", "/tmp/archive", "--repo", "brad-jones/doup-openspec"]);
    expect(runs[0]!.env).toMatchObject({ PATH: "/bin", GH_HOST: "github.com", GH_TOKEN: "tok" });
  });

  test("prefers the step's own GH_TOKEN over the token", async () => {
    const { run, runs } = fakeGh(0);
    await verifyProvenance("/tmp/archive", "tok", { GH_TOKEN: "github-dot-com" }, run);
    expect(runs[0]!.env["GH_TOKEN"]).toBe("github-dot-com");
  });

  test("fails when the attestation doesn't check out", async () => {
    const { run } = fakeGh(1);
    await expect(verifyProvenance("/tmp/archive", "tok", {}, run)).rejects.toThrow(
      "The provenance of /tmp/archive couldn't be verified",
    );
  });

  test("fails the same way when gh can't be run", async () => {
    const { run } = fakeGh(Object.assign(new Error("spawn gh ENOENT"), { code: "ENOENT" }));
    const verify = verifyProvenance("/tmp/archive", "tok", {}, run);
    await expect(verify).rejects.toThrow("The provenance of /tmp/archive couldn't be verified");
    await expect(verify).rejects.toThrow("ENOENT");
  });
});
