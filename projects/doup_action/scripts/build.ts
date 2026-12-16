#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import * as path from "node:path";

const projectDir = path.join(import.meta.dir, "..");

/** The first line of every bundle, which the release checks to know which version a bundle was built with. */
export function banner(version: string): string {
  return `// doup action ${version}`;
}

/**
 * Bundles the action into one file, with every dependency, as GitHub runs it as is with no install step. The version
 * is baked in, so the action knows which doup to download, & is also written as the bundle's first line.
 */
export async function buildAction(version: string, outFile: string): Promise<void> {
  const result = await Bun.build({
    entrypoints: [path.join(projectDir, "src/index.ts")],
    outdir: path.dirname(outFile),
    naming: path.basename(outFile),
    target: "node",
    format: "esm",
    minify: false,
    banner: banner(version),
    define: { __DOUP_VERSION__: JSON.stringify(version) },
  });

  if (!result.success) {
    for (const log of result.logs) console.error(log);
    throw new Error("Failed to bundle the action.");
  }

  console.log(`Built ${outFile} (doup ${version})`);
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Bundles the GitHub Action into a single file, baking in the version of doup that it runs.",
  })
    .extend(help(), schema())
    .flags({
      version: {
        type: "string",
        default: "0.0.0-dev",
        description: "The doup version the action runs by default, SemVer without a v prefix.",
      },
      out: {
        type: "path",
        default: path.join(projectDir, "bin/index.js"),
        description: "Where to write the bundle.",
      },
    })
    .action(async ({ flags: { version, out } }) => {
      await buildAction(version, out);
    })
    .execute();
}
