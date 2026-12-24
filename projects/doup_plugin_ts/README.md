# @doup/plugin

doup's TypeScript plugin SDK, & the guide to writing a **script plugin**: one TypeScript (or JavaScript) file in your
repository that doup runs as a plugin, for those bespoke jobs where you'd otherwise reach for Renovate's custom regex
manager ([ADR-0010](../../docs/decisions/0010-script-plugins-declare-dependencies-inline.md)). You implement a plugin
role's methods; the SDK handles everything about JSON-RPC.

```yaml
# doup.yaml
ecosystems:
  - use: ./.doup/ecosystems/tools.ts
```

Add one with `doup add ./.doup/ecosystems/tools.ts`, the path read from the repo config's dir. Script plugins are never
locked: what runs is the script as it is in the repository.

## How a script runs

doup runs each script plugin in a container, with every guarantee an image plugin gets: its own sandbox, its secrets
only as placeholders swapped by the proxy, its network rules, & its config as env vars
([ADR-0068](../../docs/decisions/0068-run-typescript-script-plugins-with-bun-and-the-sdk-the-host-supplies.md)):

- The image is [Bun](https://bun.com)'s, `docker.io/oven/bun:1-slim` unless the bot admin sets another with
  `script_runtimes.typescript` (eg: one pinned by digest). The script runs as `bun run --install=fallback`.
- The script is written into the container at `/doup/plugin/<file>`, & runs from `/doup/plugin`. An ecosystem plugin's
  workspace is at `/workspace` (read-only, except while applying updates); a platform plugin has none.
- `@doup/plugin` is the host's own copy of this SDK, so it always matches the doup running it & needs no network.
- **Other packages are declared inline**, with a version or range in the import, eg: `import { parse } from "yaml@2"`.
  Bun installs them as the container starts, through doup's proxy & within the plugin's network rules. A plugin with
  `network: false`, or whose `allow` list doesn't include the package registry, can only use the SDK & Bun's built ins:
  an import it can't install makes the container exit, & the host reports it as crashed, with the reason.
- Its config (`with`, with the shared `with` merged in) arrives as env vars, eg: `with: { token: ... }` is
  `process.env.TOKEN`, as for any plugin.

Python scripts are not supported yet. A script ecosystem has no notes plugins (those are declared by an ecosystem
image's labels), so its release notes come only from its own `fetchReleaseNotes`.

## Writing one

Import a `serve*` function & call it with an object implementing the role's methods. Each method gets its params,
already checked against the interface's types, & a context: `ctx.host` holds the host's methods (eg: `hostRun`, for
ecosystems), & `ctx.signal` fires if the connection ends. A method may return its result or a promise of it.

This is [`examples/tools.ts`](examples/tools.ts), an ecosystem that keeps the GitHub release versions in a repo's
`tools.txt` current, & that doup's own end to end tests run:

```ts
import { readFile, writeFile } from "node:fs/promises";
import { type ecosystem, httpError, invalidWorkspace, logger, notFound, serveEcosystem } from "@doup/plugin";

const manifest = "tools.txt";
const path = `/workspace/${manifest}`;

async function readTools(): Promise<[string, string][]> {
  let text: string;
  try {
    text = await readFile(path, "utf8");
  } catch {
    return [];
  }
  return text.split("\n").filter((line) => line.trim() !== "" && !line.startsWith("#")).map((line, i) => {
    const [repository, version, ...rest] = line.trim().split(/\s+/);
    if (!repository || !version || rest.length > 0) {
      throw invalidWorkspace(`line ${i + 1} of ${manifest} isn't "<owner>/<repo> <version>"`);
    }
    return [repository, version];
  });
}

serveEcosystem({
  async discoverDeps() {
    const tools = await readTools();
    console.log(`found ${tools.length} tools in ${manifest}`);
    return tools.map(([name, version]): ecosystem.Dependency => ({
      name,
      registry: null,
      currentVersion: version,
      occurrences: [{ manifestPath: manifest, lockPath: null, currentVersion: version, lockedVersion: null }],
    }));
  },

  async lookupVersions({ dependency }) {
    const res = await fetch(`https://api.github.com/repos/${dependency.name}/releases/latest`, {
      headers: { accept: "application/vnd.github+json" },
    });
    if (res.status === 404) throw notFound(`${dependency.name} has no releases`);
    if (!res.ok) throw httpError(`asking GitHub for ${dependency.name}'s releases`, `HTTP ${res.status}`);
    const { tag_name } = (await res.json()) as { tag_name: string };
    const latest = tag_name.replace(/^v/, "");
    return latest === dependency.currentVersion ? null : { next: latest };
  },

  fetchReleaseNotes: () => [],

  async applyUpdates({ dependency, to }) {
    const text = await readFile(path, "utf8");
    const updated = text.split("\n").map((line) => {
      const [repository] = line.trim().split(/\s+/);
      return repository === dependency.name ? `${repository} ${to}` : line;
    });
    await writeFile(path, updated.join("\n"));
    logger.info("updated a tool", { tool: dependency.name, to });
  },
});
```

### The roles

| Function         | Implements                                                                                            | Optional methods  |
| ---------------- | ----------------------------------------------------------------------------------------------------- | ----------------- |
| `serveEcosystem` | `discoverDeps`, `lookupVersions`, `fetchReleaseNotes`, `applyUpdates` (& `resolveSources`)            | `resolveSources`  |
| `servePlatform`  | `createPr`, `updatePr`, `closePr`, `listOpenPrs`, `listClosedPrs`, `listNewPrs` (& `inspectBranches`) | `inspectBranches` |
| `serveNotes`     | `fetchReleaseNotes`                                                                                   | none              |

What each method must do is in the role's document in [`doup_plugin`](../doup_plugin/README.md). A method the document
calls optional may be left out: it then fails as "unsupported", which the host reads as not implemented. Leaving out any
other method makes the script exit with status 1 before serving, naming it.

The role's types are namespaced by role: `ecosystem.Dependency`, `platform.PullRequest`, `notes.ReleaseNote`, & the
errors the host's methods fail with, eg: `ecosystem.ErrRunExited.is(err)` after `ctx.host.hostRun(...)`.

### Logging

Standard output belongs to the protocol, so from the SDK's import on nothing a script writes reaches it:

- `console.debug`, `log`, `info`, `warn` & `error` are sent to the host as `host.log`, at `debug`, `info`, `info`,
  `warn` & `error`, carrying the trace context of the call they were written while handling. Before serving starts, eg:
  at the script's top level, they (& `process.stdout.write`) go to standard error, which the host also logs.
- `logger.info(message, attributes)` (& `debug`, `warn`, `error`) adds structured attributes, eg:
  `logger.warn("skipped", { manifest: "tools.txt" })`.

### Errors

Throw one of the plugin error kinds to fail a method with it, a message about its own context & any causes, outermost
first: `invalidConfig`, `invalidInput`, `invalidWorkspace`, `notFound`, `httpError`, `invalidResponse`, `ioError`,
`containerError`, `unsupported` & `otherError`, or `pluginError(kind, message, ...causes)`. A cause that is an `Error`
adds its own `cause` chain. Anything else thrown reaches the host as an undeclared error, of kind "other", with its
message. A result that doesn't match its method's type is never sent: the host gets an error saying why.

### Editor support

`@doup/plugin` isn't published yet, so an editor can't resolve it from a script's directory. The SDK's surface is
everything in this guide; publishing its types is a planned follow-up.

## Inside

- `gen/{ecosystem,platform,notes}/bindings.ts` are `doup_bindgen --target typescript` output from
  [`doup_plugin`](../doup_plugin/)'s documents, regenerated by `pixi run -- task plugin_ts:generate`. Never edit them.
- `src/` is the SDK: `serve.ts` (`serve*`, `logger`), `errors.ts` (the error kinds) & `stdio.ts` (the stdout guard,
  installed by `index.ts` as it is imported). It runs over [`@doup/jsonrpc`](../doup_jsonrpc_ts/README.md).
- doup_host bundles it, with its runtime & vscode-jsonrpc, into `projects/doup_host/gen/sdk/typescript/` (`task
  host:generate`), & writes that bundle into every script's container.
- `bun test projects/doup_plugin_ts` (part of `task test:unit`) serves each role over in-memory streams against the
  generated host side, & runs [`testdata/plugin.ts`](testdata/plugin.ts) as a process to check its stdout & exit status.
  `task lint` type checks it in strict mode.
