import * as core from "@actions/core";
import { buildDoupEnv, type Env, hasBotConfigFile, splitArgs } from "./env.ts";
import { type Exec, exec, installDoup } from "./install.ts";
import { runnerTarget, type Target } from "./platform.ts";
import { devVersion, resolveVersion } from "./version.ts";

// Replaced with the version the action is built with, see scripts/build.ts.
declare const __DOUP_VERSION__: string | undefined;

/** Everything the action does to the outside world, so tests can fake it. */
export type MainDeps = {
  bakedVersion: string;
  env: Env;
  cwd: string;
  getInput: (name: string) => string;
  setSecret: (secret: string) => void;
  setFailed: (message: string) => void;
  info: (message: string) => void;
  target: () => Target;
  install: (version: string, target: Target, token: string) => Promise<string>;
  run: Exec;
};

const defaultDeps = (): MainDeps => ({
  bakedVersion: typeof __DOUP_VERSION__ === "undefined" ? devVersion : __DOUP_VERSION__,
  env: process.env,
  cwd: process.cwd(),
  getInput: (name) => core.getInput(name),
  setSecret: (secret) => core.setSecret(secret),
  setFailed: (message) => core.setFailed(message),
  info: (message) => core.info(message),
  target: () => runnerTarget(),
  install: (version, target, token) => installDoup(version, target, token),
  run: exec,
});

/** Installs the doup to run & runs it, throwing when the step should fail. */
export async function runAction(deps: MainDeps): Promise<void> {
  // Masked first, so nothing the step logs can show it.
  const token = deps.getInput("token");
  if (token !== "") deps.setSecret(token);

  const version = resolveVersion(deps.getInput("version"), deps.bakedVersion);
  const args = splitArgs(deps.getInput("args"));
  if (args.length === 0) throw new Error("The args input must not be empty.");
  const env = buildDoupEnv({ token }, deps.env, hasBotConfigFile(deps.cwd));

  const dir = await deps.install(version, deps.target(), token);

  deps.info(`doup ${args.join(" ")}`);
  const code = await deps.run(`${dir}/doup`, args, env as NodeJS.ProcessEnv);
  if (code !== 0) throw new Error(`doup exited with code ${code}`);
}

/** The action's entrypoint: runs it, failing the step with the error when it throws. */
export async function main(deps: MainDeps = defaultDeps()): Promise<void> {
  try {
    await runAction(deps);
  } catch (error) {
    deps.setFailed(error instanceof Error ? error.message : String(error));
  }
}
