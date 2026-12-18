#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { createHash } from "node:crypto";
import { chmod, copyFile, mkdir, mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { checksumsName, installScripts } from "./release-artifacts";

const root = path.join(import.meta.dir, "..");

// Every release ships for these, see openspec/specs/release/artifacts.
export const platforms = [
  { os: "linux", arch: "amd64" },
  { os: "linux", arch: "arm64" },
  { os: "darwin", arch: "amd64" },
  { os: "darwin", arch: "arm64" },
  { os: "windows", arch: "amd64" },
  { os: "windows", arch: "arm64" },
] as const;
export type Platform = (typeof platforms)[number];

// The binaries that are released as archives. Each ships with the README written for its users: doup's is the repo's
// root README, as projects/doup_cli/README.md is for people working on doup.
export const binaries = [
  { name: "doup", project: "doup_cli", readme: "README.md" },
  { name: "doup_bindgen", project: "doup_bindgen", readme: "projects/doup_bindgen/README.md" },
] as const;
export type Binary = (typeof binaries)[number];

export function exeName(name: string, os: string): string {
  return os === "windows" ? `${name}.exe` : name;
}

export function archiveName(name: string, { os, arch }: Platform): string {
  return `${name}-${os}-${arch}.${os === "windows" ? "zip" : "tar.gz"}`;
}

// Where `task build` writes a binary, eg: projects/doup_cli/bin/doup-linux-amd64.
export function builtPath(binary: Binary, { os, arch }: Platform): string {
  return path.join("projects", binary.project, "bin", exeName(`${binary.name}-${os}-${arch}`, os));
}

// The files of an archive, all at its root.
export function archiveEntries(binary: Binary, platform: Platform): string[] {
  return [exeName(binary.name, platform.os), "LICENSE", "README.md"];
}

export async function packageArchive(binary: Binary, platform: Platform, outDir: string): Promise<string> {
  const built = path.join(root, builtPath(binary, platform));
  if (!(await Bun.file(built).exists())) throw new Error(`${built} is missing, run \`task build\` first.`);

  // Stage the archive's files, renamed to what they're called inside it.
  const staging = await mkdtemp(path.join(tmpdir(), "doup-package-"));
  try {
    const [exe, license, readme] = archiveEntries(binary, platform);
    await copyFile(built, path.join(staging, exe!));
    await chmod(path.join(staging, exe!), 0o755);
    await copyFile(path.join(root, "LICENSE"), path.join(staging, license!));
    await copyFile(path.join(root, binary.readme), path.join(staging, readme!));

    // Write the archive, with no owner or group of the machine that built it.
    const out = path.join(outDir, archiveName(binary.name, platform));
    const entries = archiveEntries(binary, platform);
    if (platform.os === "windows") {
      await $`zip -q -X ${out} ${entries}`.cwd(staging);
    } else {
      await $`tar --owner=0 --group=0 --numeric-owner -czf ${out} ${entries}`.cwd(staging);
    }
    return out;
  } finally {
    await rm(staging, { recursive: true, force: true });
  }
}

// The sha256sum formatted lines of the archives, sorted by name.
export async function checksums(archives: string[]): Promise<string> {
  const lines = await Promise.all(
    archives.map(async (archive) => {
      const hash = createHash("sha256").update(new Uint8Array(await Bun.file(archive).arrayBuffer())).digest("hex");
      return `${hash}  ${path.basename(archive)}`;
    }),
  );
  return lines.sort((a, b) => a.split("  ")[1]!.localeCompare(b.split("  ")[1]!)).join("\n") + "\n";
}

export async function packageAll(outDir: string = path.join(root, "dist")): Promise<string[]> {
  await rm(outDir, { recursive: true, force: true });
  await mkdir(outDir, { recursive: true });
  const archives: string[] = [];
  for (const binary of binaries) {
    for (const platform of platforms) {
      const archive = await packageArchive(binary, platform, outDir);
      console.log(`packaged ${path.relative(root, archive)}`);
      archives.push(archive);
    }
  }

  // The checksums & the install scripts are published, & attested, alongside the archives.
  await Bun.write(path.join(outDir, checksumsName), await checksums(archives));
  console.log(`wrote ${checksumsName}`);
  for (const script of installScripts) {
    const out = path.join(outDir, script);
    await copyFile(path.join(root, "scripts", "install", script), out);
    console.log(`copied ${script}`);
  }
  return archives;
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Packages the built doup & doup_bindgen binaries into the release archives, in dist/.",
  })
    .extend(help(), schema())
    .flags({
      out: {
        type: "path",
        default: path.join(root, "dist"),
        description: "Where to write the archives. It is emptied first.",
      },
    })
    .action(async ({ flags: { out } }) => {
      await packageAll(out);
    })
    .execute();
}
