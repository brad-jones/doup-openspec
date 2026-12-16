import { archiveName, binaries, platforms } from "./package";

// Official images are published under this namespace, see openspec/specs/release/artifacts & doup_config's
// OfficialNamespace.
export const registry = "ghcr.io/brad-jones/doup-openspec";

export const source = "https://github.com/brad-jones/doup-openspec";

// The images each release publishes, each built from projects/<project>/Dockerfile with its bin/ as the context.
// Plugins are also tagged latest, the proxy isn't, as every doup runs the proxy of its own version.
export const images = [
  {
    name: "proxy",
    project: "doup_proxy",
    latest: false,
    description: "The proxy every doup plugin container reaches the network through.",
  },
  {
    name: "platform-github",
    project: "doup_platform_github",
    latest: true,
    description: "doup's official GitHub platform plugin.",
  },
  {
    name: "ecosystem-go",
    project: "doup_ecosystem_go",
    latest: true,
    description: "doup's official Go ecosystem plugin.",
  },
] as const;
export type Image = (typeof images)[number];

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
