import { archiveName, binaries, platforms } from "./package";

// Official images are published under this namespace, see openspec/specs/release/artifacts & doup_config's
// OfficialNamespace.
export const registry = "ghcr.io/brad-jones/doup-openspec";

export const source = "https://github.com/brad-jones/doup-openspec";

// The images each release publishes, each built from projects/<project>/Dockerfile with its bin/ as the context.
// Every image is also tagged latest. The proxy is the exception to being built at release time: every push builds &
// pushes it as `next`, before doup is built, so doup holds its digest, & a release only adds tags to that image, see
// docs/releasing.md.
export const images = [
  {
    name: "proxy",
    project: "doup_proxy",
    latest: true,
    prebuilt: true,
    description: "The proxy every doup plugin container reaches the network through.",
  },
  {
    name: "platform-github",
    project: "doup_platform_github",
    latest: true,
    prebuilt: false,
    description: "doup's official GitHub platform plugin.",
  },
  {
    name: "ecosystem-go",
    project: "doup_ecosystem_go",
    latest: true,
    prebuilt: false,
    description: "doup's official Go ecosystem plugin.",
  },
  {
    name: "notes-github",
    project: "doup_notes_github",
    latest: true,
    prebuilt: false,
    description: "doup's official GitHub notes plugin.",
  },
  {
    name: "ecosystem-doup",
    project: "doup_ecosystem_doup",
    latest: true,
    prebuilt: false,
    description: "doup's official ecosystem plugin for doup's own plugin pins.",
    // Declared as the label `dev.doup.notes.github`, pinned by the digest of the notes image published just before it.
    notes: { github: "notes-github" },
  },
] as const;
export type Image = (typeof images)[number];

// The notes plugins an image depends on, by the name its ecosystem calls them by, to the name of their image.
export function notesOf(image: Image): Record<string, string> {
  return "notes" in image ? image.notes : {};
}

// The labels that declare an image's notes plugins, each pinned by the digest it was published with, see ADR-0048.
// `digests` holds the digest of every image published so far, by image name: an image is published after the images it
// depends on, so each one is there.
export function dependencyLabels(image: Image, digests: ReadonlyMap<string, string>, to: string = registry): string[] {
  return Object.entries(notesOf(image)).map(([name, dependency]) => {
    const digest = digests.get(dependency);
    if (!digest) throw new Error(`${image.name} depends on ${dependency}, which isn't published before it.`);
    return `dev.doup.notes.${name}=${to}/${dependency}@${digest}`;
  });
}

// The tag every push's proxy image is pushed under. It moves with every push, so only its digest is ever relied on.
export const nextTag = "next";

export const proxy = images[0];

export function nextImageRef(image: Image, to: string = registry): string {
  return `${to}/${image.name}:${nextTag}`;
}

// The reference an image is pinned by, eg: ghcr.io/brad-jones/doup-openspec/proxy@sha256:...
export function digestRef(image: Image, digest: string, to: string = registry): string {
  return `${to}/${image.name}@${digest}`;
}

export const digestPattern = /^sha256:[0-9a-f]{64}$/;

// Image tags have no v prefix, so version ranges can match them.
export function imageTags(image: Image, version: string, to: string = registry): string[] {
  const repo = `${to}/${image.name}`;
  return [`${repo}:${version}`, ...(image.latest ? [`${repo}:latest`] : [])];
}

// The name a step output carries an image's digest under, eg: platform_github_digest.
export function digestOutput(image: Image): string {
  return `${image.name.replaceAll("-", "_")}_digest`;
}

// Every archive a release publishes.
export function archiveNames(): string[] {
  return binaries.flatMap((binary) => platforms.map((platform) => archiveName(binary.name, platform)));
}

// The install scripts, in scripts/install/, & the checksums of the archives, all published with their archives under
// these names, see openspec/specs/release/install.
export const installScripts = ["install.sh", "install.ps1"] as const;
export const checksumsName = "checksums.txt";

// Everything a release publishes as GitHub release assets.
export function releaseAssetNames(): string[] {
  return [...archiveNames(), checksumsName, ...installScripts];
}

// The GitHub Action, relative to the repo's root. Release PRs copy its source action.yml to the root, where `uses:
// owner/repo@ref` reads it, & commit it with the bundle it runs. Both are git ignored, see docs/releasing.md.
export const actionSource = "projects/doup_action/action.yml";
export const actionManifest = "action.yml";
export const actionBundle = "projects/doup_action/dist/index.js";

// The first line of an action bundle built with the version, see projects/doup_action/scripts/build.ts.
export function actionBanner(version: string): string {
  return `// doup action ${version}`;
}
