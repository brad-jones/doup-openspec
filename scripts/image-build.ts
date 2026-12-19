import { $ } from "bun";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { z } from "zod";
import { type Image, imageTags, registry as defaultRegistry, source } from "./release-artifacts";

const root = path.join(import.meta.dir, "..");

export const imageArchs = ["amd64", "arm64"] as const;

// Every layer & the image's config are stamped with this time, not the time of the build or of the binaries' files, so
// building the same binaries again gives the same image, digest included. The epoch, as ko does.
const sourceDateEpoch = "0";

export type BuildOptions = {
  image: Image;
  version: string;
  // The image's build context, its project's bin/ or a downloaded copy of it.
  context: string;
  registry?: string;
  // Pushes the image under its tags, else only builds it. Docker must be logged in to the registry already.
  push?: boolean;
};

function labels(image: Image, version: string): string[] {
  return [
    `org.opencontainers.image.source=${source}`,
    `org.opencontainers.image.url=${source}`,
    "org.opencontainers.image.licenses=MIT",
    `org.opencontainers.image.version=${version}`,
    `org.opencontainers.image.description=${image.description}`,
  ].flatMap((label) => ["--label", label]);
}

// Builds the image for both platforms from the binaries in its context, the Dockerfile only copies them in so no
// emulation is needed, & returns its digest. The image is the same whether it's pushed or only built, so the digest of a
// build tells what a push of the same binaries will publish. That needs a buildx builder that can build several
// platforms & rewrite timestamps, so not Docker's default one.
export async function buildImage(o: BuildOptions): Promise<string> {
  const dir = await mkdtemp(path.join(tmpdir(), "doup-image-"));
  try {
    const meta = path.join(dir, "metadata.json");
    // No provenance from buildx, actions/attest is the one source of provenance, see design D8.
    // rewrite-timestamp applies SOURCE_DATE_EPOCH to the layers' files. Both exporters are told to use OCI media types,
    // as their defaults differ in some buildkit versions, & a different media type is a different digest.
    const exporter = o.push
      ? "type=image,push=true,oci-mediatypes=true,rewrite-timestamp=true"
      : `type=oci,dest=${path.join(dir, "image.tar")},oci-mediatypes=true,rewrite-timestamp=true`;
    await $`docker buildx build ${[
      "--platform",
      imageArchs.map((arch) => `linux/${arch}`).join(","),
      "--provenance=false",
      "--file",
      path.join(root, "projects", o.image.project, "Dockerfile"),
      ...labels(o.image, o.version),
      ...imageTags(o.image, o.version, o.registry ?? defaultRegistry).flatMap((tag) => ["--tag", tag]),
      "--metadata-file",
      meta,
      "--output",
      exporter,
      o.context,
    ]}`.env({ ...Bun.env, SOURCE_DATE_EPOCH: sourceDateEpoch });
    const digest = z.object({ "containerimage.digest": z.string() }).parse(await Bun.file(meta).json());
    return digest["containerimage.digest"];
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}
