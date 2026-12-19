#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { existsSync } from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import { z } from "zod";

type ShellPromise = ReturnType<typeof $>;

const root = path.join(import.meta.dir, "..");

export const actions = ["tidy", "tidy-check", "lint", "test"] as const;
export type Action = (typeof actions)[number];

export const kinds = ["unit", "integration", "e2e"] as const;
export type Kind = (typeof kinds)[number];

const goWork = z.object({ Use: z.array(z.object({ DiskPath: z.string() })).default([]) });

// Integration & end to end test modules are the ones whose path ends in /tests, see the go-modules instructions.
export function filterModules(dirs: string[], kind?: Kind): string[] {
  if (!kind) return dirs;
  return dirs.filter((dir) => (kind === "unit") !== dir.replace(/[\\/]+$/, "").endsWith("/tests"));
}

// The subdirectory of a tests module holding its end to end tests: the ones that need docker, the network or a binary
// built from the source tree, none of which Go's test cache can see. Everything else in tests/ is integration.
export const e2eDir = "e2e";

// The package patterns to test. Unit & e2e take whole directory trees, but integration is every package of a tests
// module except those in its e2e directory, which go test patterns can't express, so they are listed.
export function testPackages(kind: Kind, dirs: string[], listed: string[] = []): string[] {
  switch (kind) {
    case "unit":
      return dirs.map((dir) => `${dir}/...`);
    case "e2e":
      return dirs.map((dir) => `${dir}/${e2eDir}/...`);
    case "integration":
      return listed.filter((pkg) => !isE2EPackage(pkg));
  }
}

// Whether an import path is in the e2e directory of a tests module, eg: .../doup_git/tests/e2e or .../tests/e2e/fixture.
export function isE2EPackage(pkg: string): boolean {
  return /\/tests\/e2e(\/|$)/.test(pkg);
}

// The race detector needs cgo, which only the tier 1 platform is guaranteed to have, see ADR-0032.
export function raceFlags(platform: NodeJS.Platform = process.platform): string[] {
  return platform === "linux" ? ["-race"] : [];
}

// The build tag of development only code, eg: the CLI's preview-progress command.
export const previewTag = "preview";

// The modules with code behind the preview tag, which get an extra tagged pass of unit tests & lint, as the untagged
// passes can't see it. Integration tests, tidy & release builds stay untagged.
export function taggedModules(dirs: string[]): string[] {
  return dirs.filter((dir) => dir.replace(/[\\/]+$/, "") === "./projects/doup_cli");
}

// A single run can cover many modules at once, the workspace lets go test take packages from several of them. Only
// e2e tests are never cached, as they use things the cache can't see. Unit & integration tests are pure.
//
// e2e packages run one at a time (-p 1): they share one Docker daemon, & some of its operations are global, eg: the
// sandbox's Prune removes every session without a live reaper, which kills the containers & networks of another
// package's tests that run without one ("removal of container ... is already in progress").
export function testArgs(
  packages: string[],
  kind: Kind,
  platform: NodeJS.Platform = process.platform,
  tags: string[] = [],
): string[] {
  return [
    "-f",
    "testname",
    "--",
    ...(kind === "e2e" ? ["-count=1", "-p", "1"] : []),
    ...raceFlags(platform),
    ...(tags.length > 0 ? ["-tags", tags.join(",")] : []),
    ...packages,
  ];
}

// Like go test, golangci-lint takes packages from several modules in one run. Parallel runs are refused outright, as
// golangci-lint holds a lock, so that is the only way to cover every module at once.
export function lintArgs(dirs: string | string[], tags: string[] = []): string[] {
  return [
    "run",
    ...(tags.length > 0 ? ["--build-tags", tags.join(",")] : []),
    ...[dirs].flat().map((dir) => `${dir}/...`),
  ];
}

// Every module registered in go.work, as paths relative to the repo root.
export async function modules(kind?: Kind): Promise<string[]> {
  const work = goWork.parse(await $`go work edit -json`.cwd(root).json());
  return filterModules(work.Use.map((_) => _.DiskPath), kind);
}

// Go's test cache re-stats every PATH directory for each exec lookup a test made, on every run, even when cached. On WSL
// the Windows directories on PATH (under /mnt) sit on a slow filesystem, making a fully cached run take a minute. Tests
// need none of them.
export function testEnv(env: Record<string, string | undefined> = process.env): Record<string, string | undefined> {
  const sep = path.delimiter;
  return { ...env, PATH: (env.PATH ?? "").split(sep).filter((dir) => !dir.startsWith("/mnt/")).join(sep) };
}

// Tidy is light enough to overlap, but cap how many run at once.
const concurrency = Math.min(os.availableParallelism(), 4);

// Runs fn in every module, up to limit at a time. A failing module doesn't stop the others, the failures are reported
// at the end. With more than one at a time the output is buffered & printed as each module finishes, so it can't mix.
async function eachModule(
  label: string,
  dirs: string[],
  fn: (dir: string) => ShellPromise,
  limit = 1,
): Promise<void> {
  const failed: string[] = [];
  const queue = [...dirs];
  const worker = async () => {
    for (let dir = queue.shift(); dir !== undefined; dir = queue.shift()) {
      if (limit === 1) {
        console.log(`${label} ${dir}`);
        if ((await fn(dir).nothrow()).exitCode !== 0) failed.push(dir);
        console.log();
        continue;
      }
      const out = await fn(dir).quiet().nothrow();
      console.log(`${label} ${dir}`);
      process.stdout.write(out.stdout);
      process.stderr.write(out.stderr);
      console.log();
      if (out.exitCode !== 0) failed.push(dir);
    }
  };
  await Promise.all(Array.from({ length: Math.min(limit, dirs.length) }, worker));
  if (failed.length > 0) throw new Error(`${label} failed in ${failed.length} module(s): ${failed.join(", ")}`);
}

// Each module must build on its own, not only inside the workspace, so tidying happens with GOWORK=off.
const noWork = { ...process.env, GOWORK: "off" };

export async function tidy(): Promise<void> {
  await eachModule(
    "Tidying",
    await modules(),
    (dir) => $`go mod tidy`.cwd(path.join(root, dir)).env(noWork),
    concurrency,
  );
}

export async function tidyCheck(): Promise<void> {
  await eachModule(
    "Checking is tidy",
    await modules(),
    (dir) => $`go mod tidy -diff`.cwd(path.join(root, dir)).env(noWork),
    concurrency,
  );
}

export async function lint(): Promise<void> {
  const dirs = await modules();
  console.log("Linting every module");
  const result = await $`golangci-lint ${lintArgs(dirs)}`.cwd(root).nothrow();
  console.log();
  const tagged = await $`golangci-lint ${lintArgs(taggedModules(dirs), [previewTag])}`.cwd(root).nothrow();
  if (result.exitCode !== 0 || tagged.exitCode !== 0) throw new Error("Linting failed, see the output above");
}

// The import paths of every package in dirs, as go test would see them.
async function listPackages(dirs: string[]): Promise<string[]> {
  const out = await $`go list ${dirs.map((dir) => `${dir}/...`)}`.cwd(root).text();
  return out.split("\n").filter((line) => line !== "");
}

// The tests modules that have an e2e directory.
async function withE2E(dirs: string[]): Promise<string[]> {
  return dirs.filter((dir) => existsSync(path.join(root, dir, e2eDir)));
}

const kindLabels: Record<Kind, string> = { unit: "Unit", integration: "Integration", e2e: "End to end" };

export async function test(kind: Kind): Promise<void> {
  const dirs = await modules(kind);
  const label = kindLabels[kind];
  let packages: string[];
  switch (kind) {
    case "unit":
      packages = testPackages(kind, dirs);
      break;
    case "e2e":
      packages = testPackages(kind, await withE2E(dirs));
      break;
    case "integration":
      packages = testPackages(kind, dirs, await listPackages(dirs));
      break;
  }
  // One run over every module lets go test schedule all the packages together & build them once.
  console.log(`${label} testing every module`);
  const result = await $`gotestsum ${testArgs(packages, kind)}`.cwd(root).env(testEnv()).nothrow();
  let failed = result.exitCode !== 0;
  console.log();
  if (kind === "unit") {
    try {
      await eachModule(
        `Unit testing with the ${previewTag} tag`,
        taggedModules(dirs),
        (dir) =>
          $`gotestsum ${testArgs([`${dir}/...`], kind, process.platform, [previewTag])}`.cwd(root).env(testEnv()),
      );
    } catch {
      failed = true;
    }
  }
  if (failed) throw new Error(`${label} testing failed, see the output above`);
}

export async function goWorkspace(action: Action, kind: Kind): Promise<void> {
  switch (action) {
    case "tidy":
      return tidy();
    case "tidy-check":
      return tidyCheck();
    case "lint":
      return lint();
    case "test":
      return test(kind);
  }
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description:
      "Runs a Go command in every go.work module (tidy, tidy-check, lint or test), failing at the end if any module did.",
  })
    .extend(help(), schema())
    .args({
      name: "action",
      type: "string",
      required: true,
      choices: actions,
      description: "tidy (go mod tidy), tidy-check (go mod tidy -diff), lint (golangci-lint) or test (gotestsum).",
    })
    .flags({
      kind: {
        type: "string",
        choices: kinds,
        default: "unit",
        description:
          "For test: unit tests every module not ending in /tests, integration the packages of those that do except their e2e directory, e2e only that directory.",
      },
    })
    .action(async ({ args: { action }, flags: { kind } }) => {
      await goWorkspace(action, kind);
    })
    .execute();
}
