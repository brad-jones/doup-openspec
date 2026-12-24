// An ecosystem script plugin that keeps the tools pinned in a repo's `tools.txt` current: each line is a GitHub
// repository & the version of its releases the repo uses, eg: `cli/cli 2.60.0`. It is the guide's example in
// README.md, & doup_host's end to end tests run it. Use it as `use: ./.doup/ecosystems/tools.ts`.

import { readFile, writeFile } from "node:fs/promises";
import { type ecosystem, httpError, invalidWorkspace, logger, notFound, serveEcosystem } from "@doup/plugin";

// An ecosystem container gets its workspace at /workspace; the script itself runs from /doup/plugin.
const manifest = "tools.txt";
const path = `/workspace/${manifest}`;

/** The tools in tools.txt, as [repository, version] pairs, in order. */
async function readTools(): Promise<[string, string][]> {
  let text: string;
  try {
    text = await readFile(path, "utf8");
  } catch {
    return []; // No tools.txt, so nothing to keep current.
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
    console.log(`found ${tools.length} tools in ${manifest}`); // Logged through the host, at info.
    return tools.map(([name, version]): ecosystem.Dependency => ({
      name,
      registry: null,
      currentVersion: version,
      occurrences: [{ manifestPath: manifest, lockPath: null, currentVersion: version, lockedVersion: null }],
    }));
  },

  async lookupVersions({ dependency }) {
    // GitHub's API, reached through doup's proxy, which adds any token the bot config gives it.
    const res = await fetch(`https://api.github.com/repos/${dependency.name}/releases/latest`, {
      headers: { accept: "application/vnd.github+json" },
    });
    if (res.status === 404) throw notFound(`${dependency.name} has no releases`);
    if (!res.ok) throw httpError(`asking GitHub for ${dependency.name}'s releases`, `HTTP ${res.status}`);
    const { tag_name } = (await res.json()) as { tag_name: string };
    const latest = tag_name.replace(/^v/, "");
    return latest === dependency.currentVersion ? null : { next: latest };
  },

  fetchReleaseNotes: () => [], // No notes: the host links to the releases instead.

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
