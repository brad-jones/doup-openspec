import { $ } from "bun";
import { appendFile, mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { z } from "zod";
import { type Image, source } from "./release-artifacts";

const root = path.join(import.meta.dir, "..");

export const imageArchs = ["amd64", "arm64"] as const;

// Appends key=value to $GITHUB_OUTPUT, when there is one, & prints it.
export async function output(key: string, value: string): Promise<void> {
  console.log(`${key}=${value}`);
  const out = Bun.env["GITHUB_OUTPUT"];
  if (out) await appendFile(out, `${key}=${value}\n`);
}

// Builds an image for both platforms from the binaries in its project's bin/ & pushes it under every tag, returning
// the digest of the pushed manifest list. The Dockerfiles only copy a binary in, so no emulation is needed. Docker must
// be logged in to the registry already.
export async function pushImage(
  o: { image: Image; version: string; tags: string[]; context: string; buildArgs?: Record<string, string> },
): Promise<string> {
  const dir = await mkdtemp(path.join(tmpdir(), "doup-image-"));
  try {
    const meta = path.join(dir, "metadata.json");
    const labels = [
      `org.opencontainers.image.source=${source}`,
      `org.opencontainers.image.url=${source}`,
      "org.opencontainers.image.licenses=MIT",
      `org.opencontainers.image.version=${o.version}`,
      `org.opencontainers.image.description=${o.image.description}`,
    ].flatMap((label) => ["--label", label]);
    // No provenance from buildx, actions/attest is the one source of provenance, see design D8.
    await $`docker buildx build ${[
      "--platform",
      imageArchs.map((arch) => `linux/${arch}`).join(","),
      "--provenance=false",
      "--file",
      path.join(root, "projects", o.image.project, "Dockerfile"),
      ...labels,
      ...Object.entries(o.buildArgs ?? {}).flatMap(([name, value]) => ["--build-arg", `${name}=${value}`]),
      ...o.tags.flatMap((tag) => ["--tag", tag]),
      "--metadata-file",
      meta,
      "--push",
      o.context,
    ]}`;
    return z.object({ "containerimage.digest": z.string() }).parse(await Bun.file(meta).json())[
      "containerimage.digest"
    ];
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}
