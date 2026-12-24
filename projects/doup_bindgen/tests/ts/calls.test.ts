// Drives the bindings generated from testdata/calls.openrpc.yaml over @doup/jsonrpc, as calls_test.go does the Go ones.

import { describe, expect, test } from "bun:test";
import * as rpc from "@doup/jsonrpc";
import { documentJSON, ErrNotFound, ErrReadFile2000, newComponent, newPeer } from "../gen/typescript/calls/bindings.ts";
import type { Exports, ExportsClient, Imports, ImportsClient } from "../gen/typescript/calls/bindings.ts";
import { pair, sleep } from "./testing.ts";

const traceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01";

function component(peer: ImportsClient, events: string[]): Exports {
  return {
    add: ({ a, b }) => a + b,
    count: () => 42,
    concat: ({ a, b }) => a + (b ?? ""),
    readFile: ({ path }) => {
      if (path === "missing") throw ErrNotFound.error();
      if (path === "huge") throw ErrReadFile2000.error();
      if (path === "full") throw new Error("disk full");
      return `content of ${path}`;
    },
    ping: async ({ message }) => `pong: ${message} (${await peer.ping({ message: `back at you: ${message}` })})`,
    hostInfo: async () => `host ${await peer.hostVersion()}`,
    wait: async ({ ms }, ctx) => {
      await Promise.race([sleep(ms), new Promise((resolve) => ctx.signal.addEventListener("abort", resolve))]);
      return ms;
    },
    event: ({ name }) => {
      events.push(name);
    },
  };
}

function connected() {
  const p = pair();
  const events: string[] = [];
  const logs: { level: string; message: string; meta: rpc.Meta | undefined }[] = [];
  const componentConn = newComponent(p.component, (peer) => component(peer, events));
  let exports!: ExportsClient;
  const imports: Imports = {
    ping: ({ message }) => `pong: ${message}`,
    hostVersion: () => "0.1.7",
    hostLog: ({ level, message }, ctx) => {
      logs.push({ level, message, meta: ctx.meta });
    },
  };
  const peerConn = newPeer(p.peer, (client) => {
    exports = client;
    return imports;
  });
  return { exports, events, logs, componentConn, peerConn, close: p.close };
}

describe("calls between generated sides", () => {
  test("requests by position, by name & either way", async () => {
    const { exports } = connected();
    expect(await exports.add({ a: 1, b: 2 })).toBe(3);
    expect(await exports.count()).toBe(42);
    expect(await exports.concat({ a: "a", b: "b" })).toBe("ab");
    expect(await exports.concat({ a: "a" })).toBe("a");
  });

  test("a handler calls back the other side", async () => {
    const { exports } = connected();
    expect(await exports.ping({ message: "hi" })).toBe("pong: hi (pong: back at you: hi)");
    expect(await exports.hostInfo()).toBe("host 0.1.7");
  });

  test("declared errors can be told apart", async () => {
    const { exports } = connected();
    expect(ErrNotFound.is(await exports.readFile({ path: "missing" }).catch((e: unknown) => e))).toBe(true);
    const huge = await exports.readFile({ path: "huge" }).catch((e: unknown) => e);
    expect(ErrReadFile2000.is(huge)).toBe(true);
    expect(ErrNotFound.is(huge)).toBe(false);
  });

  test("other errors are -32603 with their own message", async () => {
    const { exports } = connected();
    const err = (await exports.readFile({ path: "full" }).catch((e: unknown) => e)) as rpc.RpcError;
    expect(err.code).toBe(-32603);
    expect(err.message).toBe("disk full");
  });

  test("notifications run their handler", async () => {
    const { exports, events } = connected();
    await exports.event({ name: "started" });
    await sleep(10);
    expect(events).toEqual(["started"]);
  });

  test("a call is cancelled by its signal, & the connection's end stops handlers", async () => {
    const { exports, close, componentConn } = connected();
    await expect(exports.wait({ ms: 1000 }, { signal: AbortSignal.timeout(10) })).rejects.toThrow();
    const pending = exports.wait({ ms: 1000 });
    await sleep(10);
    close();
    await expect(pending).rejects.toBeInstanceOf(rpc.ConnectionClosedError);
    expect(await componentConn.closed).toBeUndefined();
  });

  test("rpc.discover returns the document", async () => {
    const { exports } = connected();
    const doc = await exports.discover();
    expect((doc as { info: { title: string } }).info.title).toBe("Calls");
    expect(doc).toEqual(JSON.parse(documentJSON));
  });

  test("calls made while handling one carry its trace context", async () => {
    const p = pair();
    newComponent(p.component, (peer) => ({
      ...component(peer, []),
      hostInfo: async () => {
        await peer.hostLog({ level: "info", message: "asked" });
        return "ok";
      },
    }));
    const seen: (rpc.Meta | undefined)[] = [];
    let exports!: ExportsClient;
    newPeer(p.peer, (client) => {
      exports = client;
      return {
        ping: () => "",
        hostVersion: () => "",
        hostLog: (_params, ctx) => {
          seen.push(ctx.meta);
        },
      };
    });
    await exports.hostInfo({ meta: { traceparent } });
    await sleep(10);
    expect(seen).toEqual([{ traceparent }]);
  });

  test("a side without every handler isn't started", () => {
    const p = pair();
    expect(() => newComponent(p.component, () => ({ add: () => 0 }) as unknown as Exports)).toThrow(
      "the exports have no handler for count",
    );
  });
});
