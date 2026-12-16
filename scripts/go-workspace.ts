#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import * as path from "node:path";
import { z } from "zod";

const root = path.join(import.meta.dir, "..");

export const actions = ["tidy", "tidy-check", "lint", "test"] as const;
export type Action = (typeof actions)[number];

export const kinds = ["unit", "integration"] as const;
export type Kind = (typeof kinds)[number];

const goWork = z.object({ Use: z.array(z.object({ DiskPath: z.string() })).default([]) });

// Integration & end to end test modules are the ones whose path ends in /tests, see the go-modules instructions.
export function filterModules(dirs: string[], kind?: Kind): string[] {
  if (!kind) return dirs;
  return dirs.filter((dir) => (kind === "integration") === dir.replace(/[\\/]+$/, "").endsWith("/tests"));
}

// The race detector needs cgo, which only the tier 1 platform is guaranteed to have, see ADR-0032.
export function raceFlags(platform: NodeJS.Platform = process.platform): string[] {
  return platform === "linux" ? ["-race"] : [];
}

export function testArgs(dir: string, kind: Kind, platform: NodeJS.Platform = process.platform): string[] {
  return [
    "-f",
    "testname",
    "--",
    ...(kind === "integration" ? ["-count=1"] : []),
    ...raceFlags(platform),
    `${dir}/...`,
  ];
}

// Every module registered in go.work, as paths relative to the repo root.
export async function modules(kind?: Kind): Promise<string[]> {
  const work = goWork.parse(await $`go work edit -json`.cwd(root).json());
  return filterModules(work.Use.map((_) => _.DiskPath), kind);
}

// Runs fn in every module in turn. A failing module doesn't stop the others, the failures are reported at the end.
async function eachModule(label: string, dirs: string[], fn: (dir: string) => Promise<number>): Promise<void> {
  const failed: string[] = [];
  for (const dir of dirs) {
    console.log(`${label} ${dir}`);
    if ((await fn(dir)) !== 0) failed.push(dir);
    console.log();
  }
  if (failed.length > 0) throw new Error(`${label} failed in ${failed.length} module(s): ${failed.join(", ")}`);
}

// Each module must build on its own, not only inside the workspace, so tidying happens with GOWORK=off.
const noWork = { ...process.env, GOWORK: "off" };

export async function tidy(): Promise<void> {
  await eachModule(
    "Tidying",
    await modules(),
    async (dir) => (await $`go mod tidy`.cwd(path.join(root, dir)).env(noWork).nothrow()).exitCode,
  );
}

export async function tidyCheck(): Promise<void> {
  await eachModule(
    "Checking is tidy",
    await modules(),
    async (dir) => (await $`go mod tidy -diff`.cwd(path.join(root, dir)).env(noWork).nothrow()).exitCode,
  );
}

export async function lint(): Promise<void> {
  await eachModule(
    "Linting",
    await modules(),
    async (dir) => (await $`golangci-lint run ${`${dir}/...`}`.cwd(root).nothrow()).exitCode,
  );
}

export async function test(kind: Kind): Promise<void> {
  const label = kind === "unit" ? "Unit testing" : "Integration testing";
  await eachModule(
    label,
    await modules(kind),
    async (dir) => (await $`gotestsum ${testArgs(dir, kind)}`.cwd(root).nothrow()).exitCode,
  );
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
        description: "For test: unit tests every module not ending in /tests, integration only those that do.",
      },
    })
    .action(async ({ args: { action }, flags: { kind } }) => {
      await goWorkspace(action, kind);
    })
    .execute();
}
