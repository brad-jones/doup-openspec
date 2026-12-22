import { describe, expect, test } from "bun:test";
import { $ } from "bun";
import { readdirSync } from "node:fs";
import * as path from "node:path";
import { z } from "zod";

const root = path.join(import.meta.dir, "..");
const projects = path.join(root, "projects");

const listing = z.object({ tasks: z.array(z.object({ name: z.string() })) });

// A project's Taskfile.yaml works on its own, so `task build` runs inside it, as well as included by the root one as
// `task <project>:build`. That only holds while it includes everything its `:other:task` dependencies name, which Task
// only reports when the dependency is about to run.
const dirs = readdirSync(projects, { withFileTypes: true })
  .filter((_) => _.isDirectory() && Bun.file(path.join(projects, _.name, "Taskfile.yaml")).size > 0)
  .map((_) => _.name);

describe("every project's Taskfile", () => {
  for (const dir of dirs) {
    test(`${dir} resolves all its tasks & their dependencies on its own`, async () => {
      const cwd = path.join(projects, dir);
      const { tasks } = listing.parse(await $`task --list-all --json`.cwd(cwd).json());
      expect(tasks.length).toBeGreaterThan(0);
      // The plugins' tasks take the plugin as PLUGIN, which the others ignore.
      for (const { name } of tasks) {
        const run = await $`task --dry ${name} PLUGIN=ecosystem/go`.cwd(cwd).nothrow().quiet();
        expect({ name, stderr: run.stderr.toString(), code: run.exitCode }).toEqual({
          name,
          stderr: expect.any(String),
          code: 0,
        });
      }
    });
  }
});

describe("the root Taskfile", () => {
  test("includes every project's Taskfile under its name", async () => {
    const { tasks } = listing.parse(await $`task --list-all --json`.cwd(root).json());
    const names = tasks.map((_) => _.name);
    for (const dir of dirs) {
      const namespace = dir.replace(/^doup_/, "");
      expect(names.some((_) => _.startsWith(`${namespace}:`))).toBe(true);
    }
  });
});
