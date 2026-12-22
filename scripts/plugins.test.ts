import { describe, expect, test } from "bun:test";
import { existsSync } from "node:fs";
import * as path from "node:path";
import { discoverPlugins, orderPlugins, parseManifest, pluginsDir } from "./plugins";

const root = path.join(import.meta.dir, "..");
const dependsOn = (dir: string, on: string[]) =>
  parseManifest(
    dir,
    `name: ${dir.replace("/", "-")}\nbinary: doup_${dir.replace("/", "_")}\ndescription: d\ndependencies: [${
      on.map((_) => `{ plugin: ${_}, arg: A, label: l, short: s }`).join(", ")
    }]\n`,
  );

describe("parseManifest", () => {
  test("applies the defaults & names the plugin's directories", () => {
    const plugin = parseManifest("notes/github", "name: notes-github\nbinary: doup_notes_github\ndescription: d\n");
    expect(plugin).toMatchObject({
      dir: "notes/github",
      project: "doup_plugins/notes/github",
      dependencies: [],
      sources: [],
    });
  });

  test("rejects an unknown key, which would otherwise be silently ignored", () => {
    expect(() => parseManifest("notes/github", "name: n\nbinary: b\ndescription: d\nsorces: []\n")).toThrow(
      "notes/github/plugin.yaml is invalid",
    );
  });
});

describe("orderPlugins", () => {
  test("puts a plugin after the plugins it depends on, otherwise by directory", () => {
    const ordered = orderPlugins([
      dependsOn("ecosystem/go", ["notes/github"]),
      dependsOn("notes/github", []),
      dependsOn("ecosystem/cargo", ["notes/github"]),
    ]);
    expect(ordered.map((_) => _.dir)).toEqual(["notes/github", "ecosystem/cargo", "ecosystem/go"]);
  });

  test("rejects a dependency that isn't a plugin & a cycle", () => {
    expect(() => orderPlugins([dependsOn("ecosystem/go", ["notes/nope"])])).toThrow("which isn't a plugin");
    expect(() => orderPlugins([dependsOn("a/a", ["b/b"]), dependsOn("b/b", ["a/a"])])).toThrow("in a cycle");
  });
});

describe("discoverPlugins", () => {
  const plugins = discoverPlugins();

  test("finds the official plugins, with each one's files beside its manifest", () => {
    expect(plugins.map((_) => _.dir).sort()).toEqual([
      "ecosystem/cargo",
      "ecosystem/doup",
      "ecosystem/go",
      "ecosystem/javascript",
      "notes/github",
      "platform/github",
    ]);
    for (const plugin of plugins) {
      for (const file of ["Dockerfile", "cmd/main.go", "go.mod"]) {
        expect(existsSync(path.join(root, pluginsDir, plugin.dir, file))).toBe(true);
      }
    }
  });

  test("every plugin's dependency is a plugin, built before it", () => {
    const dirs = plugins.map((_) => _.dir);
    for (const plugin of plugins) {
      for (const dependency of plugin.dependencies) {
        expect(dirs.indexOf(dependency.plugin)).toBeLessThan(dirs.indexOf(plugin.dir));
      }
    }
  });
});
