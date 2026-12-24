// A script plugin, as an author writes one, that stdio.test.ts runs under bun & drives as the host would.

import { serveEcosystem } from "../index.ts";
import type { EcosystemPlugin } from "../index.ts";

// Top level output, before serving: it must reach standard error, never the protocol stream.
console.log("starting");
process.stdout.write("x\n");

const plugin: EcosystemPlugin = {
  discoverDeps: () => {
    console.log("found", 2);
    return [];
  },
  lookupVersions: () => null,
  fetchReleaseNotes: () => [],
  applyUpdates: () => {},
};

if (process.env.DOUP_TEST_MISSING) delete (plugin as Partial<EcosystemPlugin>).applyUpdates;
serveEcosystem(plugin);
