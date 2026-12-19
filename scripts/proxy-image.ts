#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import * as path from "node:path";
import semver from "semver";
import { z } from "zod";
import { output, pushImage } from "./image-build";
import { nextImageRef, proxy, registry as defaultRegistry } from "./release-artifacts";

const root = path.join(import.meta.dir, "..");

// Builds the proxy image from the binaries `task build:doup_proxy` made & pushes it as `next`, returning its digest. It
// runs before doup is built, so doup can be built holding the digest, & is the image a release later tags, see
// docs/releasing.md.
export async function pushProxy(o: { version: string; registry: string }): Promise<string> {
  if (!Bun.env["CI"]) throw new Error("Pushing only happens in CI, where CI is set.");
  const digest = await pushImage({
    image: proxy,
    version: o.version,
    tags: [nextImageRef(proxy, o.registry)],
    context: path.join(root, "projects", proxy.project, "bin"),
  });
  await output("proxy_digest", digest);
  return digest;
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Pushes the proxy image of VERSION as `next` & writes its digest to $GITHUB_OUTPUT & --out.",
  })
    .extend(help(), schema())
    .args({
      name: "version",
      description: "The version doup is being built as, SemVer without a v prefix.",
      schema: z.string().refine((_) => semver.valid(_) === _, "must be a SemVer version without a v prefix"),
    })
    .flags({
      out: { type: "path", description: "A file to write the digest to, for the release to check doup against." },
      registry: { type: "string", default: defaultRegistry, description: "The namespace the image is pushed under." },
    })
    .action(async ({ args: { version }, flags }) => {
      const digest = await pushProxy({ version, registry: flags.registry });
      if (flags.out) await Bun.write(flags.out, `${digest}\n`);
    })
    .execute();
}
