#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import * as path from "node:path";
import semver from "semver";
import { z } from "zod";
import { buildImage } from "./image-build";
import { images } from "./release-artifacts";

const root = path.join(import.meta.dir, "..");
const proxy = images.find((_) => _.name === "proxy")!;

// Builds the proxy image of the version from its binaries, without pushing it, & returns its digest. doup is built with
// that digest, so it runs exactly the proxy image the release goes on to publish, see
// docs/decisions/0046-pin-the-proxy-image-by-digest-in-doup-and-build-it-reproducibly.md.
export async function proxyDigest(version: string, context: string): Promise<string> {
  return buildImage({ image: proxy, version, context });
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Builds the proxy image of a version without pushing it, & writes its digest to a file.",
  })
    .extend(help(), schema())
    .args({
      name: "version",
      description: "The version of doup, SemVer without a v prefix.",
      schema: z.string().refine((_) => semver.valid(_) === _, "must be a SemVer version without a v prefix"),
    })
    .flags({
      context: {
        type: "path",
        default: path.join(root, "projects", proxy.project, "bin"),
        description: "The image's build context, holding the proxy's linux binaries.",
      },
      out: { type: "path", required: true, description: "The file to write the digest to, eg: sha256:abc..." },
    })
    .action(async ({ args: { version }, flags }) => {
      const digest = await proxyDigest(version, flags.context);
      await Bun.write(flags.out, digest);
      console.log(`proxy image ${version} is ${digest}`);
    })
    .execute();
}
