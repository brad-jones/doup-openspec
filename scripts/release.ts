#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import { $ } from "bun";
import { appendFile, mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";
import semver from "semver";
import { z } from "zod";
import { buildImage, imageArchs } from "./image-build";
import { archiveName, binaries, exeName, type Platform, platforms } from "./package";
import { proxyDigest } from "./proxy-digest";
import { parseMarker, stripReleaseMetadata } from "./release-prepare";
import {
  actionBanner,
  actionBundle,
  actionManifest,
  actionSource,
  digestOutput,
  type Image,
  images,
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

export type Options = {
  version: string;
  pr?: string;
  repo: string;
  archives: string;
  images: string;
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
export async function verifyArtifacts(o: Pick<Options, "version" | "archives" | "images">): Promise<void> {
  // Every archive is there, & the doup of this machine's platform reports the version.
  for (const name of releaseAssetNames()) {
    if (!(await Bun.file(path.join(o.archives, name)).exists())) {
      throw new Error(`${name} is missing in ${o.archives}.`);
    }
  }
  const host = hostPlatform();
  if (!host) throw new Error(`No doup archive is released for ${process.platform}/${process.arch}.`);
  const dir = await mkdtemp(path.join(tmpdir(), "doup-verify-"));
  try {
    const doup = binaries.find((_) => _.name === "doup")!;
    await $`tar -xf ${path.join(o.archives, archiveName(doup.name, host))} -C ${dir}`;
    const exe = path.join(dir, host.os === "windows" ? "doup.exe" : "doup");
    const output = await $`${exe} --version`.text();
    if (!isVersionOutput(output, o.version)) throw new Error(`doup reports "${output.trim()}", not ${o.version}.`);
    console.log(`doup ${host.os}-${host.arch} reports ${o.version}`);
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

  // Every doup runs the proxy image it was built with the digest of, so the image the release is about to publish must
  // be that one. It's built again from the downloaded binaries, as it is when it's published.
  await verifyProxyDigest(
    o,
    await proxyDigest(o.version, path.join(o.images, "doup_proxy", "bin")),
  );
}

// Checks the doup of every platform's archive holds the digest of the proxy image the release publishes.
export async function verifyProxyDigest(o: Pick<Options, "version" | "archives">, digest: string): Promise<void> {
  const doup = binaries.find((_) => _.name === "doup")!;
  for (const platform of platforms) {
    const bytes = await archivedBinary(path.join(o.archives, archiveName(doup.name, platform)), doup.name, platform);
    if (!containsVersion(bytes, digest)) {
      throw new Error(
        `doup ${platform.os}-${platform.arch} wasn't built to run the proxy image ${digest} that publishing ${o.version} gives.`,
      );
    }
  }
  console.log(`every doup runs the proxy image ${digest}`);
}

// The bytes of a binary in its release archive, a zip on windows & a tarball elsewhere.
export async function archivedBinary(archive: string, name: string, platform: Platform): Promise<Uint8Array> {
  const exe = exeName(name, platform.os);
  const bytes = platform.os === "windows"
    ? await $`unzip -p ${archive} ${exe}`.bytes()
    : await $`tar -xOf ${archive} ${exe}`.bytes();
  if (bytes.length === 0) throw new Error(`${exe} is missing in ${archive}.`);
  return bytes;
}

async function output(key: string, value: string): Promise<void> {
  console.log(`${key}=${value}`);
  const out = Bun.env["GITHUB_OUTPUT"];
  if (out) await appendFile(out, `${key}=${value}\n`);
}

function requireCI(): void {
  if (!Bun.env["CI"]) throw new Error("Publishing only happens in the release job, where CI is set.");
}

// Builds each image for this machine's architecture from the downloaded binaries, exactly as it will be published, &
// runs it with stdin closed, which every image's binary exits 0 on. That catches an image that can't start, eg: a binary
// that lost its execute bit, which the integration tests can't, as they build their images from source.
export async function smokeImages(o: Pick<Options, "images">): Promise<void> {
  const host = hostPlatform();
  if (host?.os !== "linux") throw new Error("The images are Linux images, smoke test them on Linux.");
  for (const image of images) {
    const tag = `doup-smoke/${image.name}:test`;
    await $`docker buildx build ${[
      "--load",
      "--platform",
      `linux/${host.arch}`,
      "--provenance=false",
      "--file",
      path.join(root, "projects", image.project, "Dockerfile"),
      "--tag",
      tag,
      path.join(o.images, image.project, "bin"),
    ]}`.quiet();
    const run = await $`docker run --rm ${tag} < /dev/null`.nothrow().quiet();
    await $`docker rmi --force ${tag}`.quiet().nothrow();
    if (run.exitCode !== 0) {
      throw new Error(`${image.name} on linux/${host.arch} exited ${run.exitCode}: ${run.stderr.toString().trim()}`);
    }
    console.log(`${image.name} starts on linux/${host.arch}`);
  }
}

// Builds & pushes every image for both platforms, from the downloaded binaries, see buildImage.
export async function publishImages(o: Options): Promise<void> {
  requireCI();
  await smokeImages(o);
  for (const image of images) {
    const digest = await buildImage({
      image,
      version: o.version,
      context: path.join(o.images, image.project, "bin"),
      registry: o.registry,
      push: true,
    });
    await output(digestOutput(image), digest);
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
        "verify (checks only), smoke-images (runs each image), images (pushes the images) or github (tags & creates the GitHub release).",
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
      registry: { type: "string", default: defaultRegistry, description: "The namespace images are pushed under." },
    })
    .action(async ({ args: { action, version }, flags }) => {
      await release(action, { version, ...flags });
    })
    .execute();
}
