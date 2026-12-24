// A component serving the plugin example's interface over its own stdin & stdout, the TypeScript twin of
// e2e/cmd/fixtureplugin, which the Go end to end tests drive with the Go peer. It writes diagnostics to stderr.

import * as rpc from "@doup/jsonrpc";
import { newComponent } from "../gen/typescript/plugin/bindings.ts";

process.stderr.write("fixtureplugin.ts: starting\n");
const conn = newComponent(rpc.fromNode(process.stdin, process.stdout), (host) => ({
  discoverDeps: async () => {
    process.stderr.write("fixtureplugin.ts: discovering dependencies\n");
    await host.hostLog({ level: "info", message: "discovering" });
    const version = await host.hostVersion();
    return [{
      name: "serde",
      currentVersion: "1.0.100",
      registry: `host ${version}`,
      occurrences: [{ manifestPath: "Cargo.toml", currentVersion: "1.0.100" }],
    }];
  },
}));
const reason = await conn.closed;
process.stderr.write(`fixtureplugin.ts: the connection ended: ${reason?.message ?? "EOF"}\n`);
process.exit(0);
