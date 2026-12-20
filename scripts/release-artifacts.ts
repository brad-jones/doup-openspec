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
    dependencies: [],
    description: "The proxy every doup plugin container reaches the network through.",
  },
  {
    name: "platform-github",
    project: "doup_platform_github",
    latest: true,
    prebuilt: false,
    dependencies: [],
    description: "doup's official GitHub platform plugin.",
  },
  {
    name: "notes-github",
    project: "doup_notes_github",
    latest: true,
    prebuilt: false,
    dependencies: [],
    description: "doup's official GitHub notes plugin.",
  },
  {
    // An image comes after the images it depends on, see dependencyArgs.
    name: "ecosystem-go",
    project: "doup_ecosystem_go",
    latest: true,
    prebuilt: false,
    dependencies: [{ arg: "NOTES_GITHUB", label: "dev.doup.notes.github", short: "github", image: "notes-github" }],
    description: "doup's official Go ecosystem plugin.",
  },
  {
    name: "ecosystem-doup",
    project: "doup_ecosystem_doup",
    latest: true,
    prebuilt: false,
    dependencies: [{ arg: "NOTES_GITHUB", label: "dev.doup.notes.github", short: "github", image: "notes-github" }],
    description: "doup's official ecosystem plugin for doup's own plugin pins.",
  },
  {
    name: "ecosystem-cargo",
    project: "doup_ecosystem_cargo",
    latest: true,
    prebuilt: false,
    dependencies: [{ arg: "NOTES_GITHUB", label: "dev.doup.notes.github", short: "github", image: "notes-github" }],
    description: "doup's official Cargo ecosystem plugin.",
  },
  {
    name: "ecosystem-javascript",
    project: "doup_ecosystem_javascript",
    latest: true,
    prebuilt: false,
    dependencies: [{ arg: "NOTES_GITHUB", label: "dev.doup.notes.github", short: "github", image: "notes-github" }],
    description: "doup's official JavaScript ecosystem plugin, for Bun, npm, pnpm & Yarn.",
  },
] as const;
export type Image = (typeof images)[number];

// The build arguments that make an image declare the images it depends on, each as `<short name>@<digest>`, see
// ADR-0048, or as `<registry>/<image>@<digest>` when the images are pushed to a namespace other than the official one,
// which a short name would not expand to. digestOf gives the digest an image of the release was published as, & throws for one not published yet,
// which keeps the order of `images` honest.
export function dependencyArgs(
  image: Image,
  digestOf: (name: string) => string,
  to: string = registry,
): Record<string, string> {
  return Object.fromEntries(
    image.dependencies.map((_) => [_.arg, `${to === registry ? _.short : `${to}/${_.image}`}@${digestOf(_.image)}`]),
  );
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
