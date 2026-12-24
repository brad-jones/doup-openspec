import { describe, expect, test } from "bun:test";
import { Conn, GeneratedCodeVersion1, requireHandlers, requireVersion, serve } from "./conn.ts";
import type { CallContext, Handled, MethodDesc, Table } from "./conn.ts";
import { ConnectionClosedError, ErrorDecl, ProtocolError, RpcError } from "./errors.ts";
import { frame, FrameWriter } from "./framing.ts";
import { pair, Pipe, RawSide, sleep } from "./testing.ts";
import { field, integer, list, nul, nullable, own, record, string } from "./types.ts";

const discoverDeps: MethodDesc = {
  name: "discoverDeps",
  kind: "request",
  paramStructure: "by-name",
  params: [],
  result: list(string),
};
const lookup: MethodDesc = {
  name: "lookupVersions",
  kind: "request",
  paramStructure: "by-name",
  params: [{ name: "name", type: string, required: true }, { name: "limit", type: integer, required: false }],
  result: record("Versions", [field("next", nullable(string), true)]),
};
const add: MethodDesc = {
  name: "add",
  kind: "request",
  paramStructure: "either",
  params: [{ name: "a", type: integer, required: true }, { name: "b", type: integer, required: true }],
  result: integer,
};
const positional: MethodDesc = {
  name: "pos",
  kind: "request",
  paramStructure: "by-position",
  params: [{ name: "a", type: integer, required: true }, { name: "b", type: integer, required: false }],
  result: integer,
};
const hostLog: MethodDesc = {
  name: "host.log",
  kind: "notification",
  paramStructure: "by-name",
  params: [{ name: "message", type: string, required: true }],
};
const hostVersion: MethodDesc = {
  name: "host.version",
  kind: "request",
  paramStructure: "by-name",
  params: [],
  result: string,
};
const close: MethodDesc = { name: "sessions.close", kind: "request", paramStructure: "by-name", params: [] };
const nullResult: MethodDesc = {
  name: "nullResult",
  kind: "request",
  paramStructure: "by-name",
  params: [],
  result: nul,
};

const ErrNotFound = new ErrorDecl(-32023, "NotFound", { causes: [] });

function table(methods: Record<string, Handled>, document?: string): Table {
  return document === undefined ? { methods } : { methods, document };
}

function h(desc: MethodDesc, handle: (params: Record<string, unknown>, ctx: CallContext) => unknown): Handled {
  return { desc, handle };
}

/** A component serving methods on one end, & a raw side on the other. */
function rawAgainst(methods: Record<string, Handled>, document?: string) {
  const p = pair();
  const conn = serve(p.a, () => table(methods, document));
  const raw = new RawSide(p.aToB, p.bToA);
  return { conn, raw };
}

/** Two connected sides, each serving its own methods. */
function sides(aMethods: Record<string, Handled>, bMethods: Record<string, Handled> = {}) {
  const p = pair();
  const a = serve(p.a, () => table(aMethods));
  const b = serve(p.b, () => table(bMethods));
  return { a, b };
}

describe("typed calls", () => {
  test("a request gets its decoded result", async () => {
    const { b } = sides({ lookupVersions: h(lookup, (params) => ({ next: `${params.name}@2` })) });
    expect(await b.call(lookup, { name: "serde" })).toEqual({ next: "serde@2" });
  });

  test("a notification runs its handler & is not answered", async () => {
    const got: unknown[] = [];
    const { b } = sides({ "host.log": h(hostLog, (params) => got.push(params.message)) });
    await b.notify(hostLog, { message: "hi" });
    await sleep(10);
    expect(got).toEqual(["hi"]);
  });

  test("params that don't match their types aren't sent", async () => {
    const { b } = sides({});
    await expect(b.call(lookup, { name: 1 })).rejects.toThrow("isn't a string");
  });
});

describe("errors", () => {
  test("a declared error reaches the caller with its code & data", async () => {
    const { b } = sides({
      lookupVersions: h(lookup, () => {
        throw ErrNotFound.error("no such package", { causes: ["404"] });
      }),
    });
    const err = await b.call(lookup, { name: "x" }).catch((e: unknown) => e);
    expect(ErrNotFound.is(err)).toBe(true);
    expect((err as RpcError).message).toBe("no such package");
    expect((err as RpcError).data).toEqual({ causes: ["404"] });
  });

  test("any other error is -32603 with its own message", async () => {
    const { conn, raw } = rawAgainst({
      discoverDeps: h(discoverDeps, () => {
        throw new Error("boom");
      }),
    });
    raw.send({ jsonrpc: "2.0", id: 1, method: "discoverDeps" });
    expect((await raw.response(1)).error).toEqual({ code: -32603, message: "boom" });
    conn.close();
  });

  test("a result that doesn't match its type is -32603", async () => {
    const { raw } = rawAgainst({ discoverDeps: h(discoverDeps, () => "not a list") });
    raw.send({ jsonrpc: "2.0", id: 1, method: "discoverDeps" });
    const err = (await raw.response(1)).error as { code: number; message: string };
    expect(err.code).toBe(-32603);
    expect(err.message).toContain("isn't a list");
  });
});

describe("dispatch", () => {
  test("an unknown method is -32601, & an unknown notification is ignored", async () => {
    const { raw } = rawAgainst({});
    raw.send({ jsonrpc: "2.0", method: "nope" });
    raw.send({ jsonrpc: "2.0", id: 7, method: "nope" });
    expect(((await raw.response(7)).error as { code: number }).code).toBe(-32601);
  });

  test("bad params are -32602 & the handler doesn't run", async () => {
    let ran = false;
    const { raw } = rawAgainst({
      lookupVersions: h(lookup, () => {
        ran = true;
        return { next: null };
      }),
    });
    raw.send({ jsonrpc: "2.0", id: 1, method: "lookupVersions", params: {} });
    raw.send({ jsonrpc: "2.0", id: 2, method: "lookupVersions", params: { name: 1 } });
    raw.send({ jsonrpc: "2.0", id: 3, method: "lookupVersions", params: ["x"] });
    for (const id of [1, 2, 3]) expect(((await raw.response(id)).error as { code: number }).code).toBe(-32602);
    expect(ran).toBe(false);
  });

  test("a request for a notification is -32600, & a notification of a request is ignored", async () => {
    let ran = 0;
    const { raw } = rawAgainst({
      "host.log": h(hostLog, () => ran++),
      discoverDeps: h(discoverDeps, () => {
        ran++;
        return [];
      }),
    });
    raw.send({ jsonrpc: "2.0", method: "discoverDeps" });
    raw.send({ jsonrpc: "2.0", id: 1, method: "host.log", params: { message: "m" } });
    expect(((await raw.response(1)).error as { code: number }).code).toBe(-32600);
    expect(ran).toBe(0);
  });

  test("an either method accepts params by position", async () => {
    const { raw } = rawAgainst({ add: h(add, (p) => (p.a as number) + (p.b as number)) });
    raw.send({ jsonrpc: "2.0", id: 1, method: "add", params: [1, 2] });
    raw.send({ jsonrpc: "2.0", id: 2, method: "add", params: { a: 3, b: 4 } });
    expect((await raw.response(1)).result).toBe(3);
    expect((await raw.response(2)).result).toBe(7);
  });

  test("a by-position call sends an array & never _meta", async () => {
    const p = pair();
    const caller = serve(p.a, () => table({}));
    const raw = new RawSide(p.aToB, p.bToA);
    void caller.call(positional, { a: 1, b: 2 }, { meta: { traceparent: "t" } });
    const sent = await raw.next();
    expect(sent.params).toEqual([1, 2]);
  });

  test("rpc.discover is answered with the document, & -32601 without one", async () => {
    const doc = JSON.stringify({ openrpc: "2.0.0", info: { title: "t" } });
    const { raw } = rawAgainst({}, doc);
    raw.send({ jsonrpc: "2.0", id: 1, method: "rpc.discover" });
    expect((await raw.response(1)).result).toEqual(JSON.parse(doc));
    const other = rawAgainst({});
    other.raw.send({ jsonrpc: "2.0", id: 2, method: "rpc.discover" });
    expect(((await other.raw.response(2)).error as { code: number }).code).toBe(-32601);
  });
});

describe("params named like Object.prototype's", () => {
  test("an optional param named constructor is absent when not given", async () => {
    const m: MethodDesc = {
      name: "m",
      kind: "request",
      paramStructure: "by-name",
      params: [{ name: "constructor", type: string, required: false }],
      result: string,
    };
    const { b } = sides({ m: h(m, (p) => String(Object.hasOwn(p, "constructor"))) });
    expect(await b.call(m, {})).toBe("false");
  });

  test("an omitted trailing by-position param named constructor isn't sent", async () => {
    const p = pair();
    const caller = serve(p.a, () => table({}));
    const raw = new RawSide(p.aToB, p.bToA);
    const m: MethodDesc = {
      name: "pos",
      kind: "request",
      paramStructure: "by-position",
      params: [{ name: "a", type: integer, required: true }, { name: "constructor", type: string, required: false }],
      result: integer,
    };
    void caller.call(m, { a: 1 });
    expect((await raw.next()).params).toEqual([1]);
  });
});

describe("a param named __proto__", () => {
  test("is sent & received, by name & by position", async () => {
    for (const paramStructure of ["by-name", "by-position"] as const) {
      const m: MethodDesc = {
        name: "m",
        kind: "request",
        paramStructure,
        params: [{ name: "__proto__", type: string, required: true }],
        result: string,
      };
      const { b } = sides({ m: h(m, (p) => own(p, "__proto__") as string) });
      expect(await b.call(m, JSON.parse('{"__proto__": "kept"}'))).toBe("kept");
    }
  });
});

describe("a method named __proto__", () => {
  test("is served like any other", async () => {
    const m: MethodDesc = { name: "__proto__", kind: "request", paramStructure: "by-name", params: [], result: string };
    const { b } = sides({ ["__proto__"]: h(m, () => "served") });
    expect(await b.call(m, undefined)).toBe("served");
  });
});

describe("_meta", () => {
  test("it reaches the handler & is removed from the params", async () => {
    let seen: unknown;
    let params: unknown;
    const { raw } = rawAgainst({
      discoverDeps: h(discoverDeps, (p, ctx) => {
        seen = ctx.meta;
        params = p;
        return [];
      }),
    });
    raw.send({ jsonrpc: "2.0", id: 1, method: "discoverDeps", params: { _meta: { traceparent: "T", foo: 1 } } });
    expect((await raw.response(1)).result).toEqual([]);
    expect(seen).toEqual({ traceparent: "T", foo: 1 });
    expect(params).toEqual({});
  });

  test("calls made while handling a call carry its trace context", async () => {
    const p = pair();
    const raw = new RawSide(p.aToB, p.bToA);
    let conn!: Conn;
    conn = serve(p.a, () =>
      table({
        discoverDeps: h(discoverDeps, async () => {
          await conn.notify(hostLog, { message: "working" });
          return [];
        }),
      }));
    raw.send({
      jsonrpc: "2.0",
      id: 1,
      method: "discoverDeps",
      params: { _meta: { traceparent: "T", tracestate: "s" } },
    });
    const log = await raw.next();
    expect(log.method).toBe("host.log");
    expect(log.params).toEqual({ message: "working", _meta: { traceparent: "T", tracestate: "s" } });
  });
});

describe("concurrency & cancellation", () => {
  test("two calls in flight each get their own result", async () => {
    const { b } = sides({
      lookupVersions: h(lookup, async (params) => {
        if (params.name === "slow") await sleep(30);
        return { next: params.name as string };
      }),
    });
    const order: string[] = [];
    const slow = b.call(lookup, { name: "slow" }).then((r) => order.push("slow") && r);
    const fast = b.call(lookup, { name: "fast" }).then((r) => order.push("fast") && r);
    expect(await Promise.all([slow, fast])).toEqual([{ next: "slow" }, { next: "fast" }]);
    expect(order).toEqual(["fast", "slow"]);
  });

  test("a handler can call back the other side", async () => {
    const p = pair();
    let plugin!: Conn;
    plugin = serve(p.a, () =>
      table({
        discoverDeps: h(discoverDeps, async () => [(await plugin.call(hostVersion, undefined)) as string]),
      }));
    const host = serve(p.b, () => table({ "host.version": h(hostVersion, () => "0.1.7") }));
    expect(await host.call(discoverDeps, undefined)).toEqual(["0.1.7"]);
  });

  test("an aborted call fails with the signal's reason & the late response is ignored", async () => {
    const { b } = sides({
      discoverDeps: h(discoverDeps, async () => {
        await sleep(50);
        return [];
      }),
    });
    const started = Date.now();
    await expect(b.call(discoverDeps, undefined, { signal: AbortSignal.timeout(10) })).rejects.toThrow();
    expect(Date.now() - started).toBeLessThan(45);
    await sleep(60);
    expect(await b.call(lookup, { name: "x" }).catch((e: RpcError) => e.code)).toBe(-32601);
  });
});

describe("waiting calls", () => {
  test("a call that has settled is no longer held for the connection's end", async () => {
    const { b } = sides({ discoverDeps: h(discoverDeps, () => []) });
    const calls = Array.from({ length: 20 }, () => b.call(discoverDeps, undefined));
    expect(b.pendingCalls).toBe(20);
    await Promise.all(calls);
    expect(b.pendingCalls).toBe(0);
    await b.call(discoverDeps, undefined, { signal: AbortSignal.timeout(1000) });
    expect(b.pendingCalls).toBe(0);
  });
});

describe("the stream guard", () => {
  test("a batch is answered once with -32600 & a null id, & nothing in it runs", async () => {
    let ran = false;
    const { raw } = rawAgainst({
      discoverDeps: h(discoverDeps, () => {
        ran = true;
        return [];
      }),
    });
    raw.send([{ jsonrpc: "2.0", id: 1, method: "discoverDeps" }, { jsonrpc: "2.0", id: 2, method: "discoverDeps" }]);
    const answer = await raw.response(null);
    expect((answer.error as { code: number }).code).toBe(-32600);
    raw.send({ jsonrpc: "2.0", id: 3, method: "discoverDeps" });
    expect((await raw.response(3)).result).toEqual([]);
    expect(ran).toBe(true);
  });

  test("content that isn't JSON is -32700, & the connection stays open", async () => {
    const { raw } = rawAgainst({ discoverDeps: h(discoverDeps, () => []) });
    raw.sendBody("{oops");
    expect(((await raw.response(null)).error as { code: number }).code).toBe(-32700);
    raw.send({ jsonrpc: "2.0", id: 1, method: "discoverDeps" });
    expect((await raw.response(1)).result).toEqual([]);
  });

  test("a message without jsonrpc 2.0 is -32600, & its handler doesn't run", async () => {
    let ran = false;
    const { raw } = rawAgainst({
      discoverDeps: h(discoverDeps, () => {
        ran = true;
        return [];
      }),
    });
    raw.send({ id: 1, method: "discoverDeps" });
    raw.send({ jsonrpc: "1.0", id: 2, method: "discoverDeps" });
    for (let i = 0; i < 2; i++) {
      const answer = await raw.response(null);
      expect((answer.error as { code: number; message: string }).code).toBe(-32600);
      expect((answer.error as { message: string }).message).toContain('"jsonrpc" must be "2.0"');
    }
    expect(ran).toBe(false);
  });

  test("JSON that is no message is -32600", async () => {
    const { raw } = rawAgainst({});
    raw.send({ hello: "world" });
    expect(((await raw.response(null)).error as { code: number }).code).toBe(-32600);
  });

  test("answers to invalid messages never land inside another frame", async () => {
    const { raw } = rawAgainst({ discoverDeps: h(discoverDeps, () => ["a".repeat(1000)]) });
    for (let i = 0; i < 50; i++) {
      raw.send({ jsonrpc: "2.0", id: i, method: "discoverDeps" });
      raw.sendBody("{oops");
    }
    for (let i = 0; i < 50; i++) expect((await raw.response(i)).result).toEqual(["a".repeat(1000)]);
    for (let i = 0; i < 50; i++) expect(((await raw.response(null)).error as { code: number }).code).toBe(-32700);
  });

  test("the writer writes each frame in one write", async () => {
    const writes: Uint8Array[] = [];
    const w = new FrameWriter({ input: new Pipe(), write: (d) => void writes.push(d) });
    await w.writeRaw({ jsonrpc: "2.0", id: 1, result: null });
    expect(writes).toHaveLength(1);
    const body = '{"jsonrpc":"2.0","id":1,"result":null}';
    expect(new TextDecoder().decode(writes[0])).toBe(`Content-Length: ${body.length}\r\n\r\n${body}`);
  });
});

describe("the end of a connection", () => {
  test("a waiting call fails saying the connection closed, & running handlers are told to stop", async () => {
    const p = pair();
    let aborted = false;
    serve(p.a, () =>
      table({
        discoverDeps: h(discoverDeps, async (_p, ctx) => {
          ctx.signal.addEventListener("abort", () => {
            aborted = true;
          });
          await sleep(1000);
          return [];
        }),
      }));
    const host = serve(p.b, () => table({}));
    const call = host.call(discoverDeps, undefined);
    await sleep(10);
    p.aToB.close();
    p.bToA.close();
    await expect(call).rejects.toBeInstanceOf(ConnectionClosedError);
    await sleep(10);
    expect(aborted).toBe(true);
    expect(await host.closed).toBeUndefined();
  });

  test("a response read just before the stream ends still answers its call", async () => {
    for (let i = 0; i < 20; i++) {
      const p = pair();
      const conn = serve(p.a, () => table({}));
      const raw = new RawSide(p.aToB, p.bToA);
      const call = conn.call(hostVersion, undefined);
      const sent = await raw.next();
      // The last frames & the end of the stream arrive together.
      raw.send({ jsonrpc: "2.0", method: "nope" });
      raw.send({ jsonrpc: "2.0", id: sent.id as number, result: "0.1.7" });
      p.bToA.close();
      expect(await call).toBe("0.1.7");
      expect(await conn.closed).toBeUndefined();
    }
  });

  test("the stream's end isn't held up by messages vscode-jsonrpc never queues", async () => {
    let finish!: () => void;
    const { conn, raw } = rawAgainst({
      discoverDeps: h(discoverDeps, () => new Promise<string[]>((resolve) => (finish = () => resolve([])))),
    });
    raw.send({ jsonrpc: "2.0", id: 1, method: "discoverDeps" });
    await sleep(10);
    // A cancel for the running call, & a second request with its id, then the end of the stream.
    raw.send({ jsonrpc: "2.0", method: "$/cancelRequest", params: { id: 1 } });
    raw.send({ jsonrpc: "2.0", id: 2, method: "discoverDeps" });
    raw.send({ jsonrpc: "2.0", id: 2, method: "discoverDeps" });
    raw.close();
    const closed = await Promise.race([conn.closed.then(() => "closed"), sleep(2000).then(() => "stuck")]);
    finish();
    expect(closed).toBe("closed");
  });

  test("closing stops reading the input & releases it", async () => {
    let released = false;
    const pipe = new Pipe();
    const input: AsyncIterable<Uint8Array> = {
      [Symbol.asyncIterator]: () => {
        const it = pipe[Symbol.asyncIterator]();
        return {
          next: () => it.next(),
          return: () => {
            released = true;
            return Promise.resolve({ value: undefined, done: true as const });
          },
        };
      },
    };
    let ran = false;
    const conn = serve({ input, write: () => {} }, () =>
      table({
        discoverDeps: h(discoverDeps, () => {
          ran = true;
          return [];
        }),
      }));
    conn.close();
    expect(released).toBe(true);
    pipe.write(frame({ jsonrpc: "2.0", id: 1, method: "discoverDeps" }));
    await sleep(20);
    expect(ran).toBe(false);
  });

  test("broken framing ends the connection with a protocol error", async () => {
    const p = pair();
    const conn = serve(p.a, () => table({}));
    p.bToA.write(new TextEncoder().encode("Content-Type: x\r\n\r\n{}"));
    expect(await conn.closed).toBeInstanceOf(ProtocolError);
  });
});

describe("null results & guards", () => {
  test("a request whose result is always null is answered null, & its call resolves", async () => {
    const { raw } = rawAgainst({ "sessions.close": h(close, () => undefined) });
    raw.send({ jsonrpc: "2.0", id: 1, method: "sessions.close" });
    expect((await raw.response(1)).result).toBeNull();
    const { b } = sides({ "sessions.close": h(close, () => undefined) });
    expect(await b.call(close, undefined)).toBeUndefined();
  });

  test("a failing null-result handler's error reaches the caller", async () => {
    const { b } = sides({
      "sessions.close": h(close, () => {
        throw ErrNotFound.error();
      }),
    });
    expect(await b.call(close, undefined).catch((e: RpcError) => e.code)).toBe(-32023);
  });

  test("a null-only result is checked as null", async () => {
    const { b } = sides({ nullResult: h(nullResult, () => null) });
    expect(await b.call(nullResult, undefined)).toBeNull();
  });

  test("requireHandlers names the first missing handler", () => {
    expect(() => requireHandlers({ a() {} }, ["a", "b"], "the exports")).toThrow("the exports have no handler for b");
  });

  test("requireVersion only accepts version 1", () => {
    expect(GeneratedCodeVersion1).toBe(1);
    expect(() => requireVersion(1)).not.toThrow();
    expect(() => requireVersion(2)).toThrow("version 2");
  });
});
