import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { createHash } from "node:crypto";
import { chmod, mkdir, mkdtemp, readdir, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";

const script = path.join(import.meta.dir, "install", "install.sh");
const archive = "doup-linux-amd64.tar.gz";

let work: string;
let server: ReturnType<typeof Bun.serve>;
let tarball: Uint8Array;
let hash: string;
let releases: Map<string, Map<string, Uint8Array | string>>;

async function exe(file: string, body: string) {
  await writeFile(file, `#!/bin/sh\n${body}\n`);
  await chmod(file, 0o755);
}

beforeAll(async () => {
  work = await mkdtemp(path.join(tmpdir(), "doup-install-test-"));

  // A release's archive holds a doup that is only a script that reports its version.
  const staging = path.join(work, "staging");
  await mkdir(staging);
  await exe(path.join(staging, "doup"), 'echo "doup 0.1.4"');
  const out = path.join(work, archive);
  const tar = Bun.spawn(["tar", "-czf", out, "-C", staging, "doup"]);
  await tar.exited;
  tarball = new Uint8Array(await Bun.file(out).arrayBuffer());
  hash = createHash("sha256").update(tarball).digest("hex");

  const good = new Map<string, Uint8Array | string>([
    [archive, tarball],
    ["checksums.txt", `${hash}  ${archive}\n`],
  ]);
  releases = new Map([
    ["latest/download", good],
    ["download/v0.1.4", good],
    [
      "download/v0.1.5",
      new Map<string, Uint8Array | string>([
        [archive, tarball],
        ["checksums.txt", `${"0".repeat(64)}  ${archive}\n`],
      ]),
    ],
    [
      "download/v0.1.6",
      new Map<string, Uint8Array | string>([
        [archive, tarball],
        ["checksums.txt", `${hash}  doup-linux-arm64.tar.gz\n`],
      ]),
    ],
    ["download/v0.1.7", new Map<string, Uint8Array | string>([["checksums.txt", `${hash}  ${archive}\n`]])],
  ]);

  server = Bun.serve({
    port: 0,
    fetch(req) {
      const url = new URL(req.url);
      const dir = path.posix.dirname(url.pathname.slice(1));
      const body = releases.get(dir)?.get(path.posix.basename(url.pathname));
      return body === undefined ? new Response("not found", { status: 404 }) : new Response(body);
    },
  });
});

afterAll(async () => {
  server.stop(true);
  await rm(work, { recursive: true, force: true });
});

type Run = { code: number; output: string; dir: string };

// Runs install.sh against the fake release server with a stubbed uname & gh on the PATH.
async function install(
  opts: {
    env?: Record<string, string>;
    gh?: "none" | "logged-out" | "accepts" | "rejects";
    uname?: [string, string];
    noDownloader?: boolean;
    existing?: boolean;
    onPath?: boolean;
    cwd?: boolean;
  } = {},
): Promise<Run> {
  const dir = await mkdtemp(path.join(work, "run-"));
  const bin = path.join(dir, "bin");
  const home = path.join(dir, "home");
  await mkdir(bin);
  await mkdir(home);

  const [os, cpu] = opts.uname ?? ["Linux", "x86_64"];
  await exe(path.join(bin, "uname"), `case "$1" in -s) echo ${os} ;; -m) echo ${cpu} ;; esac`);
  const gh = opts.gh ?? "none";
  if (gh !== "none") {
    await exe(
      path.join(bin, "gh"),
      `case "$1" in auth) exit ${gh === "logged-out" ? 1 : 0} ;; attestation) exit ${gh === "rejects" ? 1 : 0} ;; esac`,
    );
  }

  const installDir = opts.env?.["DOUP_INSTALL_DIR"] ?? path.join(home, ".local", "bin");
  if (opts.existing) {
    await mkdir(installDir, { recursive: true });
    await exe(path.join(installDir, "doup"), 'echo "doup 0.0.1"');
  }

  // A PATH of just the tools the script needs, so a downloader can be left out.
  let searchPath = `${bin}:${process.env["PATH"]}`;
  if (opts.noDownloader) {
    const tools = path.join(dir, "tools");
    await mkdir(tools);
    for (
      const tool of ["sh", "tar", "sha256sum", "mktemp", "rm", "cut", "awk", "mkdir", "cp", "chmod", "mv", "dirname"]
    ) {
      const found = Bun.which(tool);
      if (found) await symlink(found, path.join(tools, tool));
    }
    searchPath = `${bin}:${tools}`;
  }

  if (opts.onPath) searchPath = `${installDir}:${searchPath}`;

  const proc = Bun.spawn(["/bin/sh", script], {
    env: {
      PATH: searchPath,
      HOME: home,
      TMPDIR: dir,
      DOUP_DOWNLOAD_URL: `http://127.0.0.1:${server.port}`,
      ...opts.env,
    },
    cwd: opts.cwd ? dir : undefined,
    stdout: "pipe",
    stderr: "pipe",
  });
  const [stdout, stderr, code] = await Promise.all([
    new Response(proc.stdout).text(),
    new Response(proc.stderr).text(),
    proc.exited,
  ]);
  return { code, output: stdout + stderr, dir };
}

// The temp dirs the script makes under TMPDIR, apart from the run's own.
async function leftovers(dir: string) {
  return (await readdir(dir)).filter((name) => name.startsWith("tmp."));
}

// install.sh needs a Unix, so these are skipped on Windows, where only install.ps1 runs.
describe.skipIf(process.platform === "win32")("install.sh", () => {
  test("installs the latest release into the default directory", async () => {
    const run = await install();
    expect(run.code).toBe(0);
    expect(run.output).toContain("Installed doup 0.1.4");
    const doup = path.join(run.dir, "home", ".local", "bin", "doup");
    expect(await Bun.file(doup).exists()).toBe(true);
    expect(await leftovers(run.dir)).toEqual([]);
  });

  test("installs a specific version, with or without the v", async () => {
    for (const version of ["0.1.4", "v0.1.4"]) {
      const run = await install({ env: { DOUP_VERSION: version } });
      expect(run.code).toBe(0);
    }
  });

  test("installs into DOUP_INSTALL_DIR, replacing an existing doup", async () => {
    const target = path.join(work, `custom-${Date.now()}`);
    const run = await install({ env: { DOUP_INSTALL_DIR: target }, existing: true });
    expect(run.code).toBe(0);
    expect(await Bun.$`${path.join(target, "doup")} --version`.text()).toContain("0.1.4");
  });

  test("resolves a relative DOUP_INSTALL_DIR for the PATH advice", async () => {
    const run = await install({ env: { DOUP_INSTALL_DIR: "tools" }, cwd: true });
    expect(run.code).toBe(0);
    expect(run.output).toContain(`export PATH="${path.join(run.dir, "tools")}:`);
    expect(await Bun.file(path.join(run.dir, "tools", "doup")).exists()).toBe(true);
  });

  test("says how to add the directory to PATH, & edits no profile", async () => {
    const run = await install();
    expect(run.output).toContain("is not on your PATH");
    expect(run.output).toContain('export PATH="');
    const files = await readdir(path.join(run.dir, "home"));
    expect(files).toEqual([".local"]);
  });

  test("is silent about PATH when the directory is on it", async () => {
    const target = path.join(work, `onpath-${Date.now()}`);
    const run = await install({ env: { DOUP_INSTALL_DIR: target }, onPath: true });
    expect(run.code).toBe(0);
    expect(run.output).not.toContain("is not on your PATH");
  });

  test("a checksum mismatch installs nothing & keeps the existing doup", async () => {
    const run = await install({ env: { DOUP_VERSION: "0.1.5" }, existing: true });
    expect(run.code).not.toBe(0);
    expect(run.output).toContain("checksum mismatch");
    const doup = path.join(run.dir, "home", ".local", "bin", "doup");
    expect(await Bun.$`${doup} --version`.text()).toContain("0.0.1");
    expect(await leftovers(run.dir)).toEqual([]);
  });

  test("an archive without a checksum entry installs nothing", async () => {
    const run = await install({ env: { DOUP_VERSION: "0.1.6" } });
    expect(run.code).not.toBe(0);
    expect(run.output).toContain("no entry");
    expect(await Bun.file(path.join(run.dir, "home", ".local", "bin", "doup")).exists()).toBe(false);
  });

  test("an unknown version is reported as not found", async () => {
    const run = await install({ env: { DOUP_VERSION: "9.9.9" } });
    expect(run.code).not.toBe(0);
    expect(run.output).toContain("release not found");
  });

  test("a failed download leaves nothing behind", async () => {
    const run = await install({ env: { DOUP_VERSION: "0.1.7" } });
    expect(run.code).not.toBe(0);
    expect(run.output).toContain("downloading");
    expect(await Bun.file(path.join(run.dir, "home", ".local", "bin", "doup")).exists()).toBe(false);
    expect(await leftovers(run.dir)).toEqual([]);
  });

  test("an unsupported platform installs nothing", async () => {
    for (const uname of [["FreeBSD", "x86_64"], ["Linux", "i686"]] as [string, string][]) {
      const run = await install({ uname });
      expect(run.code).not.toBe(0);
      expect(run.output).toContain("unsupported");
    }
  });

  test("macOS on Intel downloads the darwin amd64 archive", async () => {
    const run = await install({ uname: ["Darwin", "x86_64"] });
    // The fake server only has the linux archive, so the request for the darwin one fails.
    expect(run.code).not.toBe(0);
    expect(run.output).toContain("doup-darwin-amd64.tar.gz");
  });

  test("needs curl or wget", async () => {
    const run = await install({ noDownloader: true });
    expect(run.code).not.toBe(0);
    expect(run.output).toContain("curl or wget");
  });

  test("verifies provenance with a logged in gh", async () => {
    const run = await install({ gh: "accepts" });
    expect(run.code).toBe(0);
    expect(run.output).toContain("Build provenance verified");
  });

  test("a rejected provenance installs nothing", async () => {
    const run = await install({ gh: "rejects" });
    expect(run.code).not.toBe(0);
    expect(await Bun.file(path.join(run.dir, "home", ".local", "bin", "doup")).exists()).toBe(false);
  });

  test("falls back to the checksum without gh, or with gh logged out", async () => {
    for (const gh of ["none", "logged-out"] as const) {
      const run = await install({ gh });
      expect(run.code).toBe(0);
      expect(run.output).toContain("only the checksum was");
    }
  });
});

// install.ps1 only runs on Windows, as it refuses other operating systems.
describe.skipIf(process.platform !== "win32" || !Bun.which("pwsh"))("install.ps1", () => {
  test("an unknown version is reported as not found", async () => {
    const proc = Bun.spawn(["pwsh", "-NoProfile", "-File", path.join(import.meta.dir, "install", "install.ps1")], {
      env: {
        ...process.env,
        DOUP_DOWNLOAD_URL: `http://127.0.0.1:${server.port}`,
        DOUP_INSTALL_DIR: path.join(work, "ps"),
        DOUP_VERSION: "9.9.9",
      },
      stdout: "pipe",
      stderr: "pipe",
    });
    const [stderr, code] = await Promise.all([new Response(proc.stderr).text(), proc.exited]);
    expect(code).not.toBe(0);
    expect(stderr).toContain("release not found");
  });
});
