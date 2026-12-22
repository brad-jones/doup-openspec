---
description: Rules for running (& writing) development tasks and automation.
applyTo: "**"
---

### Task Runner

We use [Task (go-task)](https://taskfile.dev/) (`Taskfile.yaml`) for orchestrating our automation. It's our own
documented interface to our tooling — it wraps extra setup (env vars, flags, pre-steps, package-manager detection) that
a bare `npm test` or `go build` would skip. Read it before guessing.

#### Where Tasks Live

The root `Taskfile.yaml` is only settings, `includes:` & the tasks that span the repo (`build`, `lint`, `tidy`…). Don't
add a project's tasks to it, and never one task per plugin:

- Cross cutting tasks are in `taskfiles/<topic>.yaml` (`init`, `test`, `release`, `review`, `run`…), each included under
  its topic's name (`task test:unit`).
- A project's own `build` & `generate` tasks are in its `projects/<project_name>/Taskfile.yaml`, included under the
  project's name without `doup_` (`task action:build` from the root). Inside the project directory `task build` runs the
  same task, so the file must work on its own:
  - Its tasks run in its own directory (`dir: "{{.TASKFILE_DIR}}"`, as an included Taskfile's tasks would otherwise run
    in the root's) so every path is relative to the project, eg: `../doup_openrpc/**/*.go`.
  - Tasks of other projects are named from the root with a leading colon (`:openrpc:generate`, `:init:bun`). The
    Taskfile includes what it needs, with `internal: true` & `aliases: [":openrpc"]`, so that name also resolves when
    the project's file is the one Task started with (Task only strips the colon when the caller is itself included).
    Include the dependencies' own dependencies too, or their `:` names don't resolve.
- Anything that scales with the number of plugins is **parametrized**, not repeated:
  `projects/doup_plugins/Taskfile.yaml` serves every official plugin from its `plugin.yaml`. Prefer a manifest, a glob &
  one task taking a var over a copy of a task per item.

Task keeps one checksum per task name, so a task that runs with different vars (eg: once per plugin) must use `method:
timestamp` or every var set shares one fingerprint. Run on its own, a project's Taskfile keeps its checksums in its own
`.task/` (git ignored), apart from the root's.

#### Additional Scripts & Automation

The `scripts/` directory holds automation that does not easily fit into a Taskfile. **Rule of thumb:** if you are
tempted to embed multi-line bash inside YAML, write a script in `scripts/` instead.

Scripts are authored in TypeScript and executed with Bun:

```bash
bun scripts/<script-name>.ts
```

> Always add the she-bang line (`#!/usr/bin/env bun`) to the top of scripts & ensure they are executable (`chmod +x
> scripts/<script-name>.ts`). This allows scripts to easily be referred to and executed anywhere in the repo, just like
> they were standalone executables.

##### Script Location

This is a monorepo and may have multiple `projects/` directories. Each with their own Taskfile. Scripts that are shared
across the entire repo should be placed in the top-level `scripts/` directory. Scripts that are specific to a project
should be placed in the `scripts/` directory of that project.

##### Writing Scripts with Crust

Scripts that accept input from the command line are built with [Crust](https://crustjs.com) (`@crustjs/core` +
`@crustjs/extensions`). Full docs: <https://crustjs.com/llms.txt>. `scripts/bump-version.ts` is the reference example of
what a good script looks like.

- Put the script's functionality in an exported function (eg: `export async function doSomething()`) and only build &
  run the CLI inside an `if (import.meta.main) { ... }` guard. The script then works standalone _and_ other scripts can
  `import` and compose the function directly, without spawning another process. The `.action()` handler should do
  nothing more than call the exported function.
- Create the CLI with `new Crust(import.meta.file, { description })` and finish with `.execute()`.
- Always add `.extend(help(), schema())` from `@crustjs/extensions` so every script has `--help` and a machine-readable
  description for agents.
- Declare inputs with `.args({...})` (positional) and `.flags({...})` (named). Validate and convert values with a
  [Zod](https://zod.dev) schema (`schema: z.string().transform(...)`) and give each input a `description`.
- Call the exported function from `.action(async ({ args, flags }) => { ... })`. Throw an `Error` on failure rather than
  calling `process.exit`; Crust's error boundary reports it.
- Use `Bun.file`, `Bun.write` and `` $`...` `` from `bun` for IO and shelling out, and `import.meta.dir` to resolve
  paths relative to the script.
- Keep scripts linear and readable, with short comments that mark each logical step.

```ts
#!/usr/bin/env bun
import { z } from "zod";
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";

// The functionality is exported so other scripts can `import { doSomething } from "./do-something"`.
export async function doSomething(target: string) {
  console.log(`Acting on ${target}`);
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, { description: "Does a thing." })
    .extend(help(), schema())
    .args({ name: "target", description: "What to act on.", schema: z.string() })
    .action(async ({ args: { target } }) => {
      await doSomething(target);
    })
    .execute();
}
```
