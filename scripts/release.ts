#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";
import semver from "semver";
import { z } from "zod";
import { attestImage } from "./attest";
import { imageArchs, output, pushImage } from "./image-build";
import { archiveName, binaries, type Platform, platforms } from "./package";
import { parseMarker, stripReleaseMetadata } from "./release-prepare";
import {
  actionBanner,
  actionBundle,
  actionManifest,
  actionSource,
  dependencyArgs,
  digestOutput,
  digestPattern,
  digestRef,
  type Image,
  images,
  imageTags,
  proxy,
  registry as defaultRegistry,
  releaseAssetNames,
} from "./release-artifacts";

const root = path.join(import.meta.dir, "..");

export const actions = ["verify", "smoke-images", "images", "github"] as const;
export type Action = (typeof actions)[number];

// Where the release job downloads the artifacts of the run named by the release PR's marker. The images artifact holds
// each image's projects/<project>/bin/, without the leading projects/.
export const defaultArchives = path.join(root, "artifacts", "archives");
export const defaultImages = path.join(root, "artifacts", "images");

// Where the release job downloads the proxy-digest artifact: the digest the build job pushed the proxy image as `next`
// under, & baked into doup.
export const defaultProxyDigest = path.join(root, "artifacts", "proxy-digest", "digest");

export type Options = {
  version: string;
  pr?: string;
  repo: string;
  archives: string;
  images: string;
  proxyDigest: string;
  registry: string;
};

// The platform of the machine running this, as the archives name it, if one is released for it.
export function hostPlatform(
  platform: NodeJS.Platform = process.platform,
  arch: string = process.arch,
): Platform | undefined {
  const os = ({ linux: "linux", darwin: "darwin", win32: "windows" } as const)[platform as "linux"];
  const goArch = ({ x64: "amd64", arm64: "arm64" } as const)[arch as "x64"];
  return os && goArch ? { os, arch: goArch } as Platform : undefined;
}

export function isVersionOutput(output: string, version: string): boolean {
  return output.trim() === `doup version ${version}`;
}

// Go links -X strings in with no terminator, so a binary built with a version holds its bytes somewhere.
export function containsVersion(binary: Uint8Array, version: string): boolean {
  return Buffer.from(binary).includes(Buffer.from(version));
}

// The bytes of a binary in a doup archive: a zip on windows, a tar.gz elsewhere.
async function archivedBinary(archive: string, platform: Platform, name: string): Promise<Uint8Array> {
  if (platform.os === "windows") return await $`unzip -p ${archive} ${`${name}.exe`}`.bytes();
  return await $`tar -xzOf ${archive} ${name}`.bytes();
}

async function readProxyDigest(file: string): Promise<string> {
  if (!(await Bun.file(file).exists())) {
    throw new Error(`${file} is missing, was the proxy-digest artifact downloaded?`);
  }
  return readDigest(await Bun.file(file).text());
}

export function readDigest(text: string): string {
  const digest = text.trim();
  if (!digestPattern.test(digest)) throw new Error(`"${digest}" isn't an image digest, eg: sha256:<64 hex digits>.`);
  return digest;
}

export function imageBinary(dir: string, image: Image, arch: string): string {
  return path.join(dir, image.project, "bin", `${image.project}-linux-${arch}`);
}

function requirePr(pr: string | undefined): string {
  if (!pr) throw new Error("--pr is required, the number of the merged release PR.");
  return pr;
}

async function prBody(repo: string, pr: string): Promise<string> {
  return (await $`gh pr view ${pr} --repo ${repo} --json body --jq .body`.text()).trim();
}

// Checks everything about to be published is what the release PR proposes, before anything is published.
export async function verify(o: Options): Promise<void> {
  const pr = requirePr(o.pr);

  // The release PR proposes this version, & it hasn't been released yet.
  const marker = parseMarker(await prBody(o.repo, pr));
  if (marker?.version !== o.version) {
    throw new Error(`Release PR #${pr} is for version ${marker?.version}, not ${o.version}.`);
  }
  if ((await $`git ls-remote --tags origin ${`refs/tags/v${o.version}`}`.cwd(root).text()).trim() !== "") {
    throw new Error(`Tag v${o.version} already exists.`);
  }

  await verifyArtifacts(o);
  await verifyAction(root, o.version);
  console.log(`verified version ${o.version} of release PR #${pr}`);
}

// Checks the checked out commit, the release PR's merge, holds the GitHub Action built with the version, so its tag is
// a usable action that runs this release's doup.
export async function verifyAction(repoRoot: string, version: string): Promise<void> {
  for (const file of [actionManifest, actionBundle]) {
    if (!(await Bun.file(path.join(repoRoot, file)).exists())) {
      throw new Error(`The checked out commit doesn't hold ${file}, was the action committed by the release PR?`);
    }
  }
  const manifest = await Bun.file(path.join(repoRoot, actionManifest)).text();
  if (manifest !== (await Bun.file(path.join(repoRoot, actionSource)).text())) {
    throw new Error(`The checked out commit's ${actionManifest} isn't a copy of ${actionSource}.`);
  }
  const firstLine = (await Bun.file(path.join(repoRoot, actionBundle)).text()).split("\n", 1)[0]!.trim();
  if (firstLine !== actionBanner(version)) {
    throw new Error(`${actionBundle} starts "${firstLine}", it wasn't built with version ${version}.`);
  }
  console.log(`${actionManifest} & ${actionBundle} are the action of ${version}`);
}

// Checks the downloaded artifacts are all there & were built with the version.
export async function verifyArtifacts(
  o: Pick<Options, "version" | "archives" | "images" | "proxyDigest">,
): Promise<void> {
  // Every archive is there, & the doup of this machine's platform reports the version.
  for (const name of releaseAssetNames()) {
    if (!(await Bun.file(path.join(o.archives, name)).exists())) {
      throw new Error(`${name} is missing in ${o.archives}.`);
    }
  }
  const host = hostPlatform();
  if (!host) throw new Error(`No doup archive is released for ${process.platform}/${process.arch}.`);
  const proxyDigest = await readProxyDigest(o.proxyDigest);
  const dir = await mkdtemp(path.join(tmpdir(), "doup-verify-"));
  try {
    const doup = binaries.find((_) => _.name === "doup")!;
    await $`tar -xf ${path.join(o.archives, archiveName(doup.name, host))} -C ${dir}`;
    const exe = path.join(dir, host.os === "windows" ? "doup.exe" : "doup");
    const version = await $`${exe} --version`.text();
    if (!isVersionOutput(version, o.version)) throw new Error(`doup reports "${version.trim()}", not ${o.version}.`);
    console.log(`doup ${host.os}-${host.arch} reports ${o.version}`);

    // The proxy image the release tags is the one doup was built to run, on every platform.
    for (const platform of platforms) {
      const archive = path.join(o.archives, archiveName(doup.name, platform));
      if (!containsVersion(await archivedBinary(archive, platform, doup.name), proxyDigest)) {
        throw new Error(`${path.basename(archive)} wasn't built with the proxy image ${proxyDigest}.`);
      }
    }
    console.log(`doup of every platform runs the proxy image ${proxyDigest}`);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }

  // Every image binary was built with the version.
  for (const image of images) {
    for (const arch of imageArchs) {
      const file = imageBinary(o.images, image, arch);
      if (!(await Bun.file(file).exists())) throw new Error(`${file} is missing.`);
      if (!containsVersion(await Bun.file(file).bytes(), o.version)) {
        throw new Error(`${file} wasn't built with version ${o.version}.`);
      }
    }
  }
}

function requireCI(): void {
  if (!Bun.env["CI"]) throw new Error("Publishing only happens in the release job, where CI is set.");
}

function requireToken(): string {
  const token = Bun.env["GITHUB_TOKEN"];
  if (!token) throw new Error("GITHUB_TOKEN is required to attest the images.");
  return token;
}

const smokeDigest = `sha256:${"0".repeat(64)}`;

// Builds each image for this machine's architecture from the downloaded binaries, exactly as it will be published, &
// runs it with stdin closed, which every image's binary exits 0 on. That catches an image that can't start, eg: a binary
// that lost its execute bit, which the integration tests can't, as they build their images from source.
export async function smokeImages(o: Pick<Options, "images">): Promise<void> {
  const host = hostPlatform();
  if (host?.os !== "linux") throw new Error("The images are Linux images, smoke test them on Linux.");
  for (const image of images) {
    const tag = `doup-smoke/${image.name}:test`;
    // The dependencies aren't pushed yet, & the image only has to start, so they are a placeholder.
    const buildArgs = Object.entries(dependencyArgs(image, () => smokeDigest)).flatMap((
      [name, value],
    ) => ["--build-arg", `${name}=${value}`]);
    await $`docker buildx build ${[
      "--load",
      "--platform",
      `linux/${host.arch}`,
      "--provenance=false",
      ...buildArgs,
      "--file",
      path.join(root, "projects", image.project, "Dockerfile"),
      "--tag",
      tag,
      path.join(o.images, image.project, "bin"),
    ]}`.quiet();
    // Each dependency must be declared by its label, or the image couldn't load it.
    for (const dependency of image.dependencies) {
      const value = dependencyArgs(image, () => smokeDigest)[dependency.arg];
      const declared =
        (await $`docker image inspect --format ${`{{index .Config.Labels "${dependency.label}"}}`} ${tag}`.text())
          .trim();
      if (declared !== value) {
        throw new Error(`${image.name} declares "${declared}" as ${dependency.label}, not "${value}".`);
      }
    }
    const run = await $`docker run --rm ${tag} < /dev/null`.nothrow().quiet();
    await $`docker rmi --force ${tag}`.quiet().nothrow();
    if (run.exitCode !== 0) {
      throw new Error(`${image.name} on linux/${host.arch} exited ${run.exitCode}: ${run.stderr.toString().trim()}`);
    }
    console.log(`${image.name} starts on linux/${host.arch}`);
  }
}

// Adds the release's tags to the proxy image the build job pushed as `next`, the one doup was built to run. It is the
// same image, so its digest, which doup holds, is unchanged.
export async function tagProxy(o: Pick<Options, "version" | "registry" | "proxyDigest">): Promise<string> {
  const digest = await readProxyDigest(o.proxyDigest);
  const tags = imageTags(proxy, o.version, o.registry).flatMap((tag) => ["--tag", tag]);
  await $`docker buildx imagetools create ${tags} ${digestRef(proxy, digest, o.registry)}`;
  return digest;
}

// Publishes every image: the proxy, by tagging what was already pushed, & the others, by building & pushing them for
// both platforms from the downloaded binaries. Docker must be logged in to the registry already.
export async function publishImages(
  o: Options,
  attest: typeof attestImage = attestImage,
  githubToken: () => string = requireToken,
): Promise<void> {
  requireCI();
  await smokeImages(o);
  const digests = new Map<string, string>();
  for (const image of images) {
    const digest = image.prebuilt ? await tagProxy(o) : await pushImage({
      image,
      version: o.version,
      tags: imageTags(image, o.version, o.registry),
      context: path.join(o.images, image.project, "bin"),
      buildArgs: dependencyArgs(image, (name) => {
        const digest = digests.get(name);
        if (!digest) throw new Error(`${image.name} depends on ${name}, which isn't published before it.`);
        return digest;
      }, o.registry),
    });
    digests.set(image.name, digest);
    await output(digestOutput(image), digest);
    // The build job attested the proxy when it pushed it.
    if (!image.prebuilt) await attest({ name: `${o.registry}/${image.name}`, digest, token: githubToken() });
  }
}

// Tags the checked out commit, the release PR's merge, & publishes the archives with the PR's notes.
export async function publishGitHub(o: Options): Promise<void> {
  requireCI();
  const pr = requirePr(o.pr);
  const notes = path.join(await mkdtemp(path.join(tmpdir(), "doup-notes-")), "notes.md");
  await Bun.write(notes, stripReleaseMetadata(await prBody(o.repo, pr)));
  const sha = (await $`git rev-parse HEAD`.cwd(root).text()).trim();
  const tag = `v${o.version}`;
  const files = releaseAssetNames().map((name) => path.join(o.archives, name));
  await $`gh release create ${tag} --repo ${o.repo} --target ${sha} --title ${tag} --notes-file ${notes} ${files}`;
  console.log(`released ${tag}`);
}

export async function release(action: Action, o: Options): Promise<void> {
  switch (action) {
    case "verify":
      return verify(o);
    case "smoke-images":
      return smokeImages(o);
    case "images":
      return publishImages(o);
    case "github":
      return publishGitHub(o);
  }
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description:
      "Publishes a release from the artifacts its PR's run built: verify them, then push the images, then the GitHub release.",
  })
    .extend(help(), schema())
    .args({
      name: "action",
      type: "string",
      required: true,
      choices: actions,
      description:
        "verify (checks only), smoke-images (runs each image), images (pushes the images, tagging the proxy) or github (tags & creates the GitHub release).",
    })
    .args({
      name: "version",
      description: "The version to release, SemVer without a v prefix.",
      schema: z.string().refine((_) => semver.valid(_) === _, "must be a SemVer version without a v prefix"),
    })
    .flags({
      pr: { type: "string", description: "The number of the merged release PR, for verify & github." },
      repo: {
        type: "string",
        required: true,
        env: { name: "GITHUB_REPOSITORY" },
        description: "The repository, eg: owner/name.",
      },
      archives: { type: "path", default: defaultArchives, description: "Where the archives artifact was downloaded." },
      images: { type: "path", default: defaultImages, description: "Where the images artifact was downloaded." },
      "proxy-digest": {
        type: "path",
        default: defaultProxyDigest,
        description: "The file in the proxy-digest artifact, the digest the proxy image was pushed as `next`.",
      },
      registry: { type: "string", default: defaultRegistry, description: "The namespace images are pushed under." },
    })
    .action(async ({ args: { action, version }, flags }) => {
      const { "proxy-digest": proxyDigest, ...rest } = flags;
      await release(action, { version, proxyDigest, ...rest });
    })
    .execute();
}
