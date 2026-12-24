// The SDK's serving over in-memory streams, against the generated peer side, as the host would call it. These import
// the SDK's modules, not its index, so the stdout guard stays out of the test runner. stdio.test.ts covers the guard.

import { describe, expect, test } from "bun:test";
import * as rpc from "@doup/jsonrpc";
import * as ecosystem from "../gen/ecosystem/bindings.ts";
import * as platform from "../gen/platform/bindings.ts";
import { errorKinds, notFound, pluginError } from "./errors.ts";
import { logger, optionalMethods, serveEcosystem, servePlatform } from "./serve.ts";
import type { EcosystemPlugin } from "./serve.ts";
import { pair, sleep } from "./testing.ts";

const traceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01";

const dependency: ecosystem.Dependency = {
  name: "serde",
  registry: null,
  occurrences: [{ manifestPath: "Cargo.toml", lockPath: null, currentVersion: "1.0.0", lockedVersion: null }],
  currentVersion: "1.0.0",
};

const basePlugin: EcosystemPlugin = {
  discoverDeps: () => [dependency],
  lookupVersions: () => ({ next: "1.0.1" }),
  fetchReleaseNotes: () => [],
  applyUpdates: () => {},
};

interface Logged {
  level: string;
  message: string;
  attributes: Record<string, unknown> | undefined;
  traceparent: string | undefined;
}

/** Serves plugin, & a host on the other side, recording its host.log calls & answering host.version & host.run. */
function hostFor(plugin: EcosystemPlugin) {
  const p = pair();
  const logs: Logged[] = [];
  const runs: { request: ecosystem.RunRequest; traceparent: string | undefined }[] = [];
  const component = serveEcosystem(plugin, { stream: p.component });
  let exports!: ecosystem.ExportsClient;
  newHost(p.peer, (client) => {
    exports = client;
    return {
      hostVersion: () => "0.1.7",
      hostLog: ({ level, message, attributes }, ctx) => {
        logs.push({ level, message, attributes, traceparent: ctx.meta?.traceparent });
      },
      hostRun: ({ request }, ctx) => {
        runs.push({ request, traceparent: ctx.meta?.traceparent });
        return { stdout: "ran", stderr: "" };
      },
    };
  });
  return { exports, logs, runs, component, close: p.close };
}

const newHost = ecosystem.newPeer;

describe("serving an ecosystem", () => {
  test("the host gets each method's answer", async () => {
    const { exports } = hostFor(basePlugin);
    expect(await exports.discoverDeps()).toEqual([dependency]);
    expect(await exports.lookupVersions({ dependency })).toEqual({ next: "1.0.1" });
  });

  test("methods get their params checked, & the host's methods, carrying the call's trace context", async () => {
    let seen: unknown;
    const { exports, runs } = hostFor({
      ...basePlugin,
      lookupVersions: async ({ dependency }, ctx) => {
        seen = dependency;
        const out = await ctx.host.hostRun({ request: { image: "docker.io/library/alpine", command: ["true"] } });
        return { next: out.stdout };
      },
    });
    expect(await exports.lookupVersions({ dependency }, { meta: { traceparent } })).toEqual({ next: "ran" });
    expect(seen).toEqual(dependency);
    expect(runs).toEqual([{ request: { image: "docker.io/library/alpine", command: ["true"] }, traceparent }]);
  });

  test("an optional method left out fails as unsupported", async () => {
    const { exports } = hostFor(basePlugin);
    const err = await exports.resolveSources({ dependency, versions: ["1.0.1"] }).catch((e: unknown) => e);
    expect(ecosystem.ErrUnsupported.is(err)).toBe(true);
  });

  test("a missing method stops serving, naming it", () => {
    const { applyUpdates: _, ...partial } = basePlugin;
    expect(() => serveEcosystem(partial as EcosystemPlugin, { stream: pair().component })).toThrow(
      "the exports have no handler for applyUpdates",
    );
  });

  test("the optional methods are still in their documents", () => {
    const eco: (keyof ecosystem.Exports)[] = [...optionalMethods.ecosystem];
    const plat: (keyof platform.Exports)[] = [...optionalMethods.platform];
    expect(eco).toEqual(["resolveSources"]);
    expect(plat).toEqual(["inspectBranches"]);
    expect(ecosystem.documentJSON).toContain('"name": "resolveSources"');
    expect(platform.documentJSON).toContain('"name": "inspectBranches"');
  });

  test("a method's signal fires when the connection ends", async () => {
    let aborted = false;
    const { exports, close } = hostFor({
      ...basePlugin,
      discoverDeps: async (ctx) => {
        ctx.signal.addEventListener("abort", () => {
          aborted = true;
        });
        await sleep(1000);
        return [];
      },
    });
    const call = exports.discoverDeps().catch(() => {});
    await sleep(10);
    close();
    await call;
    await sleep(10);
    expect(aborted).toBe(true);
  });
});

describe("a class-based plugin", () => {
  class Tools implements EcosystemPlugin {
    readonly version = "2.0.0";
    discoverDeps() {
      return [dependency];
    }
    lookupVersions() {
      return { next: this.version };
    }
    fetchReleaseNotes() {
      return [];
    }
    applyUpdates() {}
    resolveSources() {
      return [{ notes: "github", source: { repository: "cli/cli" }, versions: ["2.0.0"] }];
    }
  }

  test("serves its prototype's methods, with itself as this, & keeps its optional ones", async () => {
    const { exports } = hostFor(new Tools());
    expect(await exports.discoverDeps()).toEqual([dependency]);
    expect(await exports.lookupVersions({ dependency })).toEqual({ next: "2.0.0" });
    const err = await exports.resolveSources({ dependency, versions: ["2.0.0"] }).catch((e: unknown) => e);
    expect(err).toEqual([{ notes: "github", source: { repository: "cli/cli" }, versions: ["2.0.0"] }]);
  });
});

describe("a frozen plugin", () => {
  test("serves, & still has its optional methods filled in", async () => {
    const { exports } = hostFor(Object.freeze({ ...basePlugin }));
    expect(await exports.discoverDeps()).toEqual([dependency]);
    const err = await exports.resolveSources({ dependency, versions: ["1.0.1"] }).catch((e: unknown) => e);
    expect(ecosystem.ErrUnsupported.is(err)).toBe(true);
  });
});

describe("errors", () => {
  test("a declared kind reaches the host with its message & causes", async () => {
    const { exports } = hostFor({
      ...basePlugin,
      lookupVersions: () => {
        throw notFound("no such package", "404 from the registry");
      },
    });
    const err = (await exports.lookupVersions({ dependency }).catch((e: unknown) => e)) as rpc.RpcError;
    expect(ecosystem.ErrNotFound.is(err)).toBe(true);
    expect(err.message).toBe("no such package");
    expect(err.data).toEqual({ causes: ["404 from the registry"] });
  });

  test("an Error cause adds its cause chain", () => {
    const err = pluginError("Io", "", new Error("read apm.yml", { cause: new Error("EACCES") }));
    expect(err.code).toBe(-32026);
    expect(err.message).toBe("A file couldn't be read or written.");
    expect(err.data).toEqual({ causes: ["read apm.yml", "EACCES"] });
  });

  test("every kind has its declared code", () => {
    expect(Object.fromEntries(Object.entries(errorKinds).map(([k, v]) => [k, v.code]))).toEqual({
      InvalidConfig: -32020,
      InvalidInput: -32021,
      InvalidWorkspace: -32022,
      NotFound: -32023,
      Http: -32024,
      InvalidResponse: -32025,
      Io: -32026,
      Container: -32027,
      Unsupported: -32028,
      Other: -32029,
    });
  });

  test("any other thrown error reaches the host as an undeclared error with its message", async () => {
    const { exports } = hostFor({
      ...basePlugin,
      discoverDeps: () => {
        throw new Error("boom");
      },
    });
    const err = (await exports.discoverDeps().catch((e: unknown) => e)) as rpc.RpcError;
    expect(err.code).toBe(-32603);
    expect(err.message).toBe("boom");
  });

  test("a result that isn't its type is never sent", async () => {
    const { exports } = hostFor({ ...basePlugin, discoverDeps: () => "nope" as never });
    const err = (await exports.discoverDeps().catch((e: unknown) => e)) as rpc.RpcError;
    expect(err.code).toBe(-32603);
    expect(err.message).toContain("isn't a list");
  });
});

describe("the logger", () => {
  test("sends host.log with its level, message & attributes, & the call's trace context", async () => {
    const { exports, logs } = hostFor({
      ...basePlugin,
      discoverDeps: () => {
        logger.warn("skipped", { manifest: "apm.yml" });
        return [];
      },
    });
    await exports.discoverDeps({ meta: { traceparent } });
    await sleep(10);
    expect(logs).toEqual([{ level: "warn", message: "skipped", attributes: { manifest: "apm.yml" }, traceparent }]);
  });
});

describe("serving a platform", () => {
  test("inspectBranches may be left out", async () => {
    const p = pair();
    const pr: platform.PullRequest = {
      number: 1,
      url: "https://example.com/1",
      headBranch: "doup/x",
      baseBranch: "main",
      version: "1.0.1",
      fingerprint: "f",
    };
    servePlatform(
      {
        createPr: () => pr,
        updatePr: () => pr,
        closePr: () => pr,
        listOpenPrs: () => [],
        listClosedPrs: () => [],
        listNewPrs: () => [],
      },
      { stream: p.component },
    );
    let exports!: platform.ExportsClient;
    platform.newPeer(p.peer, (client) => {
      exports = client;
      return { hostVersion: () => "0.1.7", hostLog: () => {} };
    });
    expect(await exports.listOpenPrs({ headBranchPrefix: "doup/" })).toEqual([]);
    const err = await exports.inspectBranches({ headBranchPrefix: "doup/" }).catch((e: unknown) => e);
    expect(platform.ErrUnsupported.is(err)).toBe(true);
  });
});
