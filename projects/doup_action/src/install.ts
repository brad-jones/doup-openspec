import * as core from "@actions/core";
import * as tc from "@actions/tool-cache";
import { spawn } from "node:child_process";
import type { Target } from "./platform.ts";

/** The repository doup is released from, its archives are downloaded from & attested by. */
export const doupRepo = "brad-jones/doup-openspec";

const tool = "doup";

export function downloadUrl(version: string, target: Target): string {
  return `https://github.com/${doupRepo}/releases/download/v${version}/doup-${target}.tar.gz`;
}

/** Runs a command with its output in the step's log, resolving its exit code. Rejects when it can't be started. */
export type Exec = (command: string, args: string[], env: NodeJS.ProcessEnv) => Promise<number>;

export const exec: Exec = (command, args, env) =>
  new Promise((resolve, reject) => {
    const child = spawn(command, args, { stdio: "inherit", env });
    child.on("error", reject);
    child.on("close", (code, signal) => resolve(code ?? (signal ? 128 : 1)));
  });

/**
 * Verifies the archive's build provenance attestation says it was built by doup's own repository.
 *
 * `gh` refuses to run without a token. The step's own `GH_TOKEN` wins over the action's token, as on GitHub Enterprise
 * Server the action's token isn't valid on github.com, where doup's attestations are.
 */
export async function verifyProvenance(
  archive: string,
  token: string,
  env: NodeJS.ProcessEnv = process.env,
  run: Exec = exec,
): Promise<void> {
  const ghEnv = { ...env, GH_HOST: "github.com", GH_TOKEN: env["GH_TOKEN"] || token };
  let code: number;
  try {
    code = await run("gh", ["attestation", "verify", archive, "--repo", doupRepo], ghEnv);
  } catch (error) {
    throw new Error(`The provenance of ${archive} couldn't be verified, as gh couldn't be run: ${message(error)}`);
  }
  if (code !== 0) {
    throw new Error(
      `The provenance of ${archive} couldn't be verified, gh attestation verify exited with code ${code}.`,
    );
  }
}

/** Everything installing doup does to the outside world, so tests can fake it. */
export type InstallDeps = {
  find: (tool: string, version: string, arch: string) => string;
  downloadTool: (url: string) => Promise<string>;
  verify: (archive: string, token: string) => Promise<void>;
  extractTar: (archive: string) => Promise<string>;
  cacheDir: (dir: string, tool: string, version: string, arch: string) => Promise<string>;
  addPath: (dir: string) => void;
  info: (message: string) => void;
};

const defaultDeps: InstallDeps = {
  find: (tool, version, arch) => tc.find(tool, version, arch),
  downloadTool: (url) => tc.downloadTool(url),
  verify: (archive, token) => verifyProvenance(archive, token),
  extractTar: (archive) => tc.extractTar(archive),
  cacheDir: (dir, tool, version, arch) => tc.cacheDir(dir, tool, version, arch),
  addPath: (dir) => core.addPath(dir),
  info: (message) => core.info(message),
};

/**
 * Installs the given version of doup from the tool cache, or else from its release, & adds it to the PATH. Returns the
 * dir that holds the `doup` executable.
 *
 * A downloaded archive is verified before it's extracted, so one that fails is never unpacked or cached.
 */
export async function installDoup(
  version: string,
  target: Target,
  token: string,
  deps: InstallDeps = defaultDeps,
): Promise<string> {
  let dir = deps.find(tool, version, target);
  if (dir) {
    deps.info(`Found doup ${version} in the tool cache`);
  } else {
    const url = downloadUrl(version, target);
    deps.info(`Downloading ${url}`);
    let archive: string;
    try {
      archive = await deps.downloadTool(url);
    } catch (error) {
      throw new Error(`Couldn't download doup ${version} from ${url}: ${message(error)}`);
    }
    await deps.verify(archive, token);
    dir = await deps.cacheDir(await deps.extractTar(archive), tool, version, target);
  }
  deps.addPath(dir);
  return dir;
}

function message(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
