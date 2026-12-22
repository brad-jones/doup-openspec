#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { readdirSync, readFileSync } from "node:fs";
import * as path from "node:path";
import { z } from "zod";

const root = path.join(import.meta.dir, "..");

// Every official plugin lives at projects/doup_plugins/<kind>/<name>/, with a plugin.yaml describing it, see
// projects/doup_plugins/README.md. Adding a plugin means adding that directory & nothing else.
export const pluginsDir = "projects/doup_plugins";
export const manifestName = "plugin.yaml";

export const registry = "ghcr.io/brad-jones/doup-openspec";

const dependency = z.object({
  // The plugin directory below projects/doup_plugins, eg: notes/github.
  plugin: z.string(),
  // The Dockerfile build argument that takes the dependency's image reference.
  arg: z.string(),
  // The image label the Dockerfile declares the dependency with.
  label: z.string(),
  // How a release names the dependency, as `<short>@<digest>`, see ADR-0048.
  short: z.string(),
}).strict();

export const manifest = z.object({
  // The image's name in the registry, eg: ecosystem-go.
  name: z.string(),
  // The executable, which is also the prefix of its files in bin/, eg: doup_ecosystem_go.
  binary: z.string(),
  description: z.string(),
  dependencies: z.array(dependency).default([]),
  // Directories of projects/ besides doup_plugin & doup_jsonrpc whose Go code the plugin is built from.
  sources: z.array(z.string()).default([]),
}).strict();

export type Plugin = z.infer<typeof manifest> & {
  // The plugin's directory below projects/doup_plugins, eg: ecosystem/go.
  dir: string;
  // The plugin's directory below projects/, eg: doup_plugins/ecosystem/go.
  project: string;
};

export function parseManifest(dir: string, text: string): Plugin {
  const parsed = manifest.safeParse(Bun.YAML.parse(text));
  if (!parsed.success) throw new Error(`${pluginsDir}/${dir}/${manifestName} is invalid: ${parsed.error.message}`);
  return { ...parsed.data, dir, project: `doup_plugins/${dir}` };
}

// Orders plugins so each comes after the plugins it depends on, & otherwise by directory.
export function orderPlugins(plugins: Plugin[]): Plugin[] {
  const byDir = new Map(plugins.map((_) => [_.dir, _]));
  const ordered: Plugin[] = [];
  const state = new Map<string, "visiting" | "done">();
  const visit = (plugin: Plugin, via: string[]) => {
    if (state.get(plugin.dir) === "done") return;
    if (state.get(plugin.dir) === "visiting") {
      throw new Error(`Plugins depend on each other in a cycle: ${via.join(" -> ")}.`);
    }
    state.set(plugin.dir, "visiting");
    for (const dep of plugin.dependencies) {
      const target = byDir.get(dep.plugin);
      if (!target) throw new Error(`${plugin.dir} depends on ${dep.plugin}, which isn't a plugin.`);
      visit(target, [...via, dep.plugin]);
    }
    state.set(plugin.dir, "done");
    ordered.push(plugin);
  };
  for (const plugin of [...plugins].sort((a, b) => a.dir.localeCompare(b.dir))) visit(plugin, [plugin.dir]);
  return ordered;
}

// Every plugin below projects/doup_plugins/, dependencies first.
export function discoverPlugins(base: string = root): Plugin[] {
  const top = path.join(base, pluginsDir);
  const plugins: Plugin[] = [];
  for (const kind of readdirSync(top, { withFileTypes: true }).filter((_) => _.isDirectory())) {
    for (const entry of readdirSync(path.join(top, kind.name), { withFileTypes: true })) {
      if (!entry.isDirectory()) continue;
      const dir = `${kind.name}/${entry.name}`;
      const file = path.join(top, dir, manifestName);
      let text: string;
      try {
        text = readFileSync(file, "utf8");
      } catch {
        continue;
      }
      plugins.push(parseManifest(dir, text));
    }
  }
  return orderPlugins(plugins);
}

export function findPlugin(dir: string, base: string = root): Plugin {
  const plugin = discoverPlugins(base).find((_) => _.dir === dir);
  if (!plugin) throw new Error(`There is no plugin ${dir}, see ${pluginsDir}/README.md.`);
  return plugin;
}

// Builds a plugin's local image for the host's architecture from the binary `task plugins:compile:plugin` made. Each dependency is
// declared by the ID of its local image, a content digest doup never pulls, see ADR-0048, so its image is built first.
export async function buildImage(plugin: Plugin, version: string, arch: string): Promise<void> {
  const all = discoverPlugins();
  const buildArgs: string[] = [];
  for (const dep of plugin.dependencies) {
    const target = all.find((_) => _.dir === dep.plugin)!;
    const id = (await $`docker image inspect --format ${"{{.Id}}"} ${`${registry}/${target.name}:${version}`}`.text())
      .trim();
    buildArgs.push("--build-arg", `${dep.arg}=${id}`);
  }
  // No provenance attestation, which would give every rebuild a new image ID & so a new fingerprint under
  // `doup update --allow-unlocked`, rebuilding every pull request.
  await $`docker build ${[
    "--provenance=false",
    "--file",
    path.join(root, pluginsDir, plugin.dir, "Dockerfile"),
    "--build-arg",
    `TARGETARCH=${arch}`,
    ...buildArgs,
    "--tag",
    `${registry}/${plugin.name}:${version}`,
    path.join(root, pluginsDir, plugin.dir, "bin"),
  ]}`;
}

if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Builds the local OCI image of a plugin of projects/doup_plugins for the host's architecture.",
  })
    .extend(help(), schema())
    .args({
      name: "plugin",
      description: "The plugin's directory below projects/doup_plugins, eg: ecosystem/go.",
      schema: z.string(),
    })
    .flags({
      version: { type: "string", default: "0.0.0-dev", description: "The image's tag." },
      arch: {
        type: "string",
        choices: ["amd64", "arm64"],
        default: process.arch === "arm64" ? "arm64" : "amd64",
        description: "The image's architecture, a Docker TARGETARCH.",
      },
    })
    .action(async ({ args: { plugin }, flags: { version, arch } }) => {
      await buildImage(findPlugin(plugin), version, arch);
    })
    .execute();
}
