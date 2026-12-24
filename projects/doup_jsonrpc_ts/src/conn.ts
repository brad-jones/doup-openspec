// A connection between the two sides of an interface: it dispatches incoming calls through a generated method table &
// makes typed calls to the other side, over vscode-jsonrpc. See design D3 of add-typescript-script-plugins & ADR-0067.

import { AsyncLocalStorage } from "node:async_hooks";
import { createMessageConnection, ParameterStructures, ResponseError } from "vscode-jsonrpc/node";
import type { Logger, MessageConnection } from "vscode-jsonrpc/node";
import {
  CODE_INTERNAL_ERROR,
  CODE_INVALID_PARAMS,
  CODE_INVALID_REQUEST,
  CODE_METHOD_NOT_FOUND,
  ConnectionClosedError,
  RpcError,
} from "./errors.ts";
import { FrameReader, FrameWriter } from "./framing.ts";
import type { Stream } from "./framing.ts";
import { CheckError, decode, encode, own, setOwn } from "./types.ts";
import type { TypeDesc } from "./types.ts";

/** The version of generated code this runtime supports, which generated code references (ADR-0021). */
export const GeneratedCodeVersion1 = 1 as const;

/** Throws unless this runtime supports generated code of that version. Generated code calls it as it loads. */
export function requireVersion(version: number): void {
  if (version !== GeneratedCodeVersion1) {
    throw new Error(`@doup/jsonrpc doesn't support bindings generated for version ${version}, only version 1`);
  }
}

/** Protocol metadata carried in `params._meta`, eg: W3C trace context. */
export interface Meta {
  traceparent?: string;
  tracestate?: string;
  [key: string]: unknown;
}

/** What a handler is given about the call it handles. */
export interface CallContext {
  /** Fires when the connection ends while the call is handled. */
  readonly signal: AbortSignal;
  /** The call's `_meta`, if it carried one. */
  readonly meta: Meta | undefined;
}

/** Options of one call. */
export interface CallOptions {
  /** Stops waiting for the answer, the call failing with the signal's reason. */
  signal?: AbortSignal;
  /** The `_meta` to send, by default the trace context of the call being handled, if any. */
  meta?: Meta;
}

/** A param of a method, in order. */
export interface ParamDesc {
  readonly name: string;
  readonly type: TypeDesc;
  readonly required: boolean;
}

/** A method one side handles & the other calls, as the generated bindings declare it. */
export interface MethodDesc {
  readonly name: string;
  readonly kind: "request" | "notification";
  readonly paramStructure: "by-name" | "by-position" | "either";
  readonly params: readonly ParamDesc[];
  /** The result's type, for a request whose result isn't always null. */
  readonly result?: TypeDesc;
}

/** `rpc.discover`, which the peer side's client calls to get the component's document. */
export const discoverMethod: MethodDesc = {
  name: "rpc.discover",
  kind: "request",
  paramStructure: "by-name",
  params: [],
  result: { kind: "any" },
};

/** A method a side handles: its description & the handler, given the decoded params by name. */
export interface Handled {
  readonly desc: MethodDesc;
  readonly handle: (params: Record<string, unknown>, ctx: CallContext) => unknown;
}

/** Every method a side handles, keyed by method name. */
export interface Table {
  readonly methods: Readonly<Record<string, Handled>>;
  /** The document as JSON, when the side answers `rpc.discover`. */
  readonly document?: string;
}

/** Options of a connection. */
export interface ConnOptions {
  /** Where the connection reports what it can't answer, eg: a failed notification. Standard error by default. */
  logger?: Logger;
}

/** Throws, naming the first missing one, unless handlers has a function for every method in methods. */
export function requireHandlers(handlers: object, methods: readonly string[], what: string): void {
  for (const name of methods) {
    if (typeof (handlers as Record<string, unknown>)[name] !== "function") {
      throw new TypeError(`${what} have no handler for ${name}`);
    }
  }
}

const callStore = new AsyncLocalStorage<{ meta: Meta | undefined }>();

/** The logger used when none is given: it writes to standard error directly, never through `console`. */
const stderrLogger: Logger = {
  error: (m) => writeStderr("error", m),
  warn: (m) => writeStderr("warn", m),
  info: () => {},
  log: () => {},
};

function writeStderr(level: string, message: string): void {
  process.stderr.write(`@doup/jsonrpc ${level}: ${message}\n`);
}

/** A connection to the other side of an interface. */
export class Conn {
  readonly #conn: MessageConnection;
  readonly #reader: FrameReader;
  readonly #writer: FrameWriter;
  readonly #handlers = new Set<AbortController>();
  /** Fails each call still waiting for its answer, once the connection ends. A call leaves it as it settles. */
  readonly #waiting = new Set<(err: Error) => void>();
  #table: Table = { methods: {} };
  #closedReason: Error | undefined;
  #isClosed = false;
  readonly #closed: Promise<Error | undefined>;
  #resolveClosed!: (reason: Error | undefined) => void;

  /** Use serve, which builds the side's table with the connection in hand, as generated code does. */
  constructor(stream: Stream, opts: ConnOptions = {}) {
    this.#closed = new Promise((resolve) => {
      this.#resolveClosed = resolve;
    });
    this.#writer = new FrameWriter(stream);
    this.#reader = new FrameReader(stream, this.#writer);
    this.#conn = createMessageConnection(this.#reader, this.#writer, opts.logger ?? stderrLogger, {
      // Counts each message as it is handled, so the reader lets the queue drain before it reports the stream's end.
      messageStrategy: {
        handleMessage: (message, next) => {
          try {
            next(message);
          } finally {
            this.#reader.handled();
          }
        },
      },
    });
    this.#conn.onRequest((method, params) => this.#onRequest(method, params));
    this.#conn.onNotification((method, params) => this.#onNotification(method, params));
    this.#conn.onClose(() => this.#end(this.#reader.error));
  }

  /** Starts reading, with the side's methods. */
  listen(table: Table): void {
    this.#table = table;
    this.#conn.listen();
  }

  /** Resolves once the connection has ended: with undefined when the other side closed it, else why it ended. */
  get closed(): Promise<Error | undefined> {
    return this.#closed;
  }

  /** How many calls are waiting for their answer. */
  get pendingCalls(): number {
    return this.#waiting.size;
  }

  /** Ends the connection: every waiting call fails & every running handler's signal fires. */
  close(): void {
    this.#end(undefined);
  }

  /** Calls a request on the other side, resolving with its decoded result (undefined when it is always null). */
  async call(desc: MethodDesc, params: object | undefined, opts: CallOptions = {}): Promise<unknown> {
    const args = this.#encodeParams(desc, params, opts.meta);
    if (this.#isClosed) throw new ConnectionClosedError(this.#closedReason);
    opts.signal?.throwIfAborted();
    const sent = this.#conn.sendRequest(desc.name, ...args);
    let raw: unknown;
    try {
      raw = await this.#race(sent, opts.signal);
    } catch (err) {
      if (opts.signal?.aborted && err === opts.signal.reason) throw err;
      if (err instanceof ConnectionClosedError) throw err;
      // vscode-jsonrpc rejects every pending call with its own error as the connection is disposed.
      if (this.#isClosed) throw new ConnectionClosedError(this.#closedReason);
      if (err instanceof ResponseError) throw new RpcError(err.code, err.message, err.data);
      throw err;
    }
    if (desc.result === undefined) return undefined;
    try {
      return decode(desc.result, raw);
    } catch (err) {
      throw new RpcError(CODE_INTERNAL_ERROR, `invalid result of ${desc.name}: ${(err as Error).message}`);
    }
  }

  /** Sends a notification, resolving once it is written. */
  async notify(desc: MethodDesc, params: object | undefined, opts: CallOptions = {}): Promise<void> {
    const args = this.#encodeParams(desc, params, opts.meta);
    if (this.#isClosed) throw new ConnectionClosedError(this.#closedReason);
    await this.#conn.sendNotification(desc.name, ...args);
  }

  /** Waits for p, unless the signal fires or the connection ends first, holding on to nothing once it settles. */
  #race<T>(p: Promise<T>, signal: AbortSignal | undefined): Promise<T> {
    return new Promise<T>((resolve, reject) => {
      const fail = (err: unknown) => {
        done();
        reject(err);
      };
      const onAbort = () => fail(signal!.reason);
      const done = () => {
        signal?.removeEventListener("abort", onAbort);
        this.#waiting.delete(fail);
      };
      signal?.addEventListener("abort", onAbort, { once: true });
      this.#waiting.add(fail);
      p.then((v) => {
        done();
        resolve(v);
      }, fail);
    });
  }

  /** The arguments of sendRequest or sendNotification: the params checked, by name with `_meta` or by position. */
  #encodeParams(desc: MethodDesc, given: object | undefined, meta: Meta | undefined): unknown[] {
    const params = given as Record<string, unknown> | undefined;
    const values: Record<string, unknown> = {};
    for (const p of desc.params) {
      const v = params === undefined ? undefined : own(params, p.name);
      if (v === undefined || v === null && !p.required) {
        if (p.required) throw new CheckError(`${desc.name}.${p.name}`, `the required param ${p.name} is missing`);
        continue;
      }
      setOwn(values, p.name, encode(p.type, v, `${desc.name}.${p.name}`));
    }
    if (desc.paramStructure === "by-position") {
      const positional: unknown[] = [];
      let last = -1;
      desc.params.forEach((p, i) => {
        if (Object.hasOwn(values, p.name)) last = i;
      });
      for (let i = 0; i <= last; i++) {
        const p = desc.params[i]!;
        positional.push(Object.hasOwn(values, p.name) ? values[p.name] : null);
      }
      return [ParameterStructures.byPosition, ...positional];
    }
    const sent = meta ?? outgoingMeta();
    if (sent && Object.keys(sent).length > 0) values._meta = sent;
    return Object.keys(values).length > 0 ? [ParameterStructures.byName, values] : [];
  }

  async #onRequest(method: string, params: unknown): Promise<unknown> {
    try {
      return await this.#request(method, params);
    } catch (err) {
      // Anything but an error response would be answered with vscode-jsonrpc's own "Request X failed" message.
      throw toResponseError(err);
    }
  }

  async #request(method: string, params: unknown): Promise<unknown> {
    if (method === "rpc.discover" && this.#table.document !== undefined) {
      return JSON.parse(this.#table.document);
    }
    const m = Object.hasOwn(this.#table.methods, method) ? this.#table.methods[method] : undefined;
    if (!m) throw new ResponseError(CODE_METHOD_NOT_FOUND, `method not found: ${method}`);
    if (m.desc.kind === "notification") {
      throw new ResponseError(
        CODE_INVALID_REQUEST,
        `invalid request: ${method} is a notification, so must not have an id`,
      );
    }
    let decoded: { params: Record<string, unknown>; meta: Meta | undefined };
    try {
      decoded = decodeParams(m.desc, params);
    } catch (err) {
      throw toResponseError(err);
    }
    let result: unknown;
    try {
      result = await this.#run(m, decoded);
    } catch (err) {
      throw toResponseError(err);
    }
    if (m.desc.result === undefined) return null;
    try {
      return encode(m.desc.result, result, `the result of ${method}`);
    } catch (err) {
      throw new ResponseError(CODE_INTERNAL_ERROR, `the result could not be encoded: ${(err as Error).message}`);
    }
  }

  async #onNotification(method: string, params: unknown): Promise<void> {
    const m = Object.hasOwn(this.#table.methods, method) ? this.#table.methods[method] : undefined;
    if (!m || m.desc.kind !== "notification") return;
    let decoded: { params: Record<string, unknown>; meta: Meta | undefined };
    try {
      decoded = decodeParams(m.desc, params);
    } catch {
      return;
    }
    try {
      await this.#run(m, decoded);
    } catch (err) {
      writeStderr("error", `the ${method} handler failed: ${(err as Error)?.message ?? String(err)}`);
    }
  }

  async #run(m: Handled, decoded: { params: Record<string, unknown>; meta: Meta | undefined }): Promise<unknown> {
    const controller = new AbortController();
    if (this.#isClosed) controller.abort(new ConnectionClosedError(this.#closedReason));
    this.#handlers.add(controller);
    try {
      const ctx: CallContext = { signal: controller.signal, meta: decoded.meta };
      return await callStore.run({ meta: decoded.meta }, () => m.handle(decoded.params, ctx));
    } finally {
      this.#handlers.delete(controller);
    }
  }

  #end(reason: Error | undefined): void {
    if (this.#isClosed) return;
    this.#isClosed = true;
    this.#closedReason = reason;
    for (const controller of this.#handlers) controller.abort(new ConnectionClosedError(reason));
    for (const fail of this.#waiting) fail(new ConnectionClosedError(reason));
    this.#waiting.clear();
    this.#writer.end();
    this.#conn.dispose();
    this.#reader.dispose();
    this.#resolveClosed(reason);
  }
}

/**
 * Builds a side of an interface on stream: makeTable is given the connection, to make the clients its handlers call
 * through, & returns the side's methods, which are checked & served at once.
 */
export function serve(stream: Stream, makeTable: (conn: Conn) => Table, opts?: ConnOptions): Conn {
  const conn = new Conn(stream, opts);
  conn.listen(makeTable(conn));
  return conn;
}

/** The `_meta` a call sends by default: the trace context of the call being handled, if any. */
function outgoingMeta(): Meta | undefined {
  const meta = callStore.getStore()?.meta;
  if (!meta) return undefined;
  const out: Meta = {};
  if (meta.traceparent !== undefined) out.traceparent = meta.traceparent;
  if (meta.tracestate !== undefined) out.tracestate = meta.tracestate;
  return Object.keys(out).length > 0 ? out : undefined;
}

/** A call's params as an object keyed by param name, checked, with any `_meta` split out. */
function decodeParams(desc: MethodDesc, params: unknown): { params: Record<string, unknown>; meta: Meta | undefined } {
  let obj: Record<string, unknown> = {};
  let meta: Meta | undefined;
  if (Array.isArray(params)) {
    if (desc.paramStructure === "by-name") {
      throw invalidParams(`${desc.name} takes its params by name, as an object`);
    }
    if (params.length > desc.params.length) {
      throw invalidParams(`${desc.name} takes at most ${desc.params.length} params, got ${params.length}`);
    }
    params.forEach((v, i) => {
      setOwn(obj, desc.params[i]!.name, v);
    });
  } else if (typeof params === "object" && params !== null) {
    if (desc.paramStructure === "by-position") {
      throw invalidParams(`${desc.name} takes its params by position, as an array`);
    }
    obj = { ...(params as Record<string, unknown>) };
    if ("_meta" in obj) {
      const m = obj._meta;
      delete obj._meta;
      if (typeof m === "object" && m !== null && !Array.isArray(m)) {
        meta = {};
        for (const [k, v] of Object.entries(m)) {
          if ((k === "traceparent" || k === "tracestate") && typeof v !== "string") continue;
          meta[k] = v;
        }
      }
    }
  } else if (params !== undefined && params !== null) {
    throw invalidParams("params must be an object or an array");
  }
  const out: Record<string, unknown> = {};
  for (const p of desc.params) {
    const v = own(obj, p.name);
    if (v === undefined || (v === null && !p.required)) {
      if (p.required) throw invalidParams(`${desc.name} requires the param ${JSON.stringify(p.name)}`);
      continue;
    }
    try {
      setOwn(out, p.name, decode(p.type, v, p.name));
    } catch (err) {
      throw invalidParams((err as Error).message);
    }
  }
  return { params: out, meta };
}

function invalidParams(message: string): ResponseError<undefined> {
  return new ResponseError(CODE_INVALID_PARAMS, `invalid params: ${message}`);
}

/** A handler's error as an error response: an RpcError keeps its code, anything else is an internal error. */
function toResponseError(err: unknown): ResponseError<unknown> {
  if (err instanceof ResponseError) return err;
  if (err instanceof RpcError) return new ResponseError(err.code, err.message, err.data);
  const message = err instanceof Error ? err.message : String(err);
  return new ResponseError(CODE_INTERNAL_ERROR, message);
}
