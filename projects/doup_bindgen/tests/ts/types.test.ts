// Round trips values through the types generated from testdata/types.openrpc.yaml, as types_test.go does the Go ones.

import { describe, expect, test } from "bun:test";
import * as rpc from "@doup/jsonrpc";
import { newComponent, newPeer } from "../gen/typescript/types/bindings.ts";
import type { Everything, ExportsClient, Secret } from "../gen/typescript/types/bindings.ts";
import { pair } from "./testing.ts";

const everything = {
  str: "not matching ^v",
  int: 42,
  num: 1.5,
  bool: true,
  strings: ["a", "b"],
  anything: [1, "two", { three: 3 }],
  attributes: { path: "Cargo.toml", depth: 2 },
  counts: { a: 1, b: 2 },
  requiredNullable: "x",
  optionalNullable: "y",
  anyOfNullable: 7,
  oneOfNullableRecord: { manifestPath: "Cargo.toml", lockPath: "Cargo.lock" },
  nullableList: ["n"],
  optionalString: "",
  optionalRecord: { manifestPath: "go.mod" },
  level: "warn",
  priority: 2,
  kind: "dependency",
  wrapped: "w",
  any: { nested: [true, null] },
  alsoAny: "anything",
  source: { url: "https://example.com" },
  occurrences: [{ path: "a" }, { path: "b" }],
  node: {
    name: "root",
    children: [{ name: "a", children: [{ name: "a1", children: [] }] }, { name: "b", children: [] }],
  },
  union: 12,
  legacy: "old",
  secret: { kind: "value", value: "v" },
  secrets: [
    { kind: "oidc", credential: { provider: "azure", tenantId: "t", clientId: "c" } },
    { kind: "oidc", credential: { provider: "aws", roleArn: "r", region: "us-east-1" } },
    { kind: "oidc", credential: { provider: "gcp", audience: "a" } },
    { kind: "value", value: "w" },
  ],
  valueSecret: { value: "alone" },
  credential: { kind: "value", value: "c" },
  untagged: { a: "x" },
  nothing: null,
} satisfies Everything;

function connected(echo: (v: Everything) => Everything = (v) => v) {
  const p = pair();
  let received: Everything | undefined;
  newComponent(p.component, () => ({
    ping: () => ({ echo: "pong" }),
    everything: ({ value }) => {
      received = value;
      return echo(value);
    },
    clear: () => {},
    secret: ({ secret }) => secret,
  }));
  let exports!: ExportsClient;
  newPeer(p.peer, (client) => {
    exports = client;
    return { ping: () => ({ echo: "" }), flush: () => {} };
  });
  return { exports, received: () => received };
}

describe("types round trip", () => {
  test("every shape survives a round trip", async () => {
    const { exports, received } = connected();
    const out = await exports.everything({ value: everything });
    expect(out).toEqual(everything);
    expect(received()).toEqual(everything);
  });

  test("a variant used on its own encodes its tag", () => {
    const encoded = rpc.encode(
      rpc.record("ValueSecret", [rpc.field("value", rpc.string, true)], {
        name: "kind",
        value: "value",
      }),
      { value: "alone" },
    );
    expect(encoded).toEqual({ kind: "value", value: "alone" });
  });

  test("a tagged union decodes by its tag", async () => {
    const { exports } = connected();
    const secret: Secret = { kind: "oidc", credential: { provider: "gcp", audience: "a" } };
    expect(await exports.secret({ secret })).toEqual(secret);
  });

  test("a result that doesn't match its type fails the call", async () => {
    const { exports } = connected((v) => ({ ...v, int: 1.5 }));
    const err = (await exports.everything({ value: everything }).catch((e: unknown) => e)) as rpc.RpcError;
    expect(err.code).toBe(-32603);
    expect(err.message).toContain("isn't an integer");
  });

  test("params that don't match their types are never sent", async () => {
    const { exports } = connected();
    await expect(exports.everything({ value: { ...everything, level: "trace" } as unknown as Everything })).rejects
      .toThrow("isn't a Level");
  });

  test("a null-only result resolves to nothing", async () => {
    const { exports } = connected();
    expect(await exports.clear({})).toBeUndefined();
  });
});
