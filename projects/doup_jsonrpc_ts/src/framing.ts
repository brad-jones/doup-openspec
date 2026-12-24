// Content-Length framing (ADR-0009) for vscode-jsonrpc: a reader that guards the stream as bindings/calls asks, & a
// writer that writes each frame whole, behind one queue the guard shares. See design D3 of add-typescript-script-plugins.

import { AbstractMessageReader, AbstractMessageWriter, Disposable } from "vscode-jsonrpc/node";
import type { DataCallback, Message, MessageReader, MessageWriter } from "vscode-jsonrpc/node";
import { CODE_INVALID_REQUEST, CODE_PARSE_ERROR, ProtocolError } from "./errors.ts";

/** Where a connection reads & writes: a stream of bytes in, & a sink for bytes out. */
export interface Stream {
  /** The bytes read, eg: `process.stdin` or a child process's stdout. */
  readonly input: AsyncIterable<Uint8Array | string>;
  /** Writes bytes out, eg: to `process.stdout`, resolving once they are written. */
  write(data: Uint8Array): void | Promise<void>;
  /** Called once the connection is over, eg: to end the output. */
  close?(): void;
}

const encoder = new TextEncoder();
const decoder = new TextDecoder();

/** Frames one message. */
export function frame(message: unknown): Uint8Array {
  const body = encoder.encode(JSON.stringify(message));
  const header = encoder.encode(`Content-Length: ${body.byteLength}\r\n\r\n`);
  const out = new Uint8Array(header.byteLength + body.byteLength);
  out.set(header, 0);
  out.set(body, header.byteLength);
  return out;
}

/** FrameWriter writes whole frames, one at a time, in the order they were queued. */
export class FrameWriter extends AbstractMessageWriter implements MessageWriter {
  readonly #stream: Stream;
  #queue: Promise<void> = Promise.resolve();
  #errors = 0;
  #ended = false;

  constructor(stream: Stream) {
    super();
    this.#stream = stream;
  }

  /** Writes a message, for vscode-jsonrpc. */
  write(msg: Message): Promise<void> {
    return this.writeRaw(msg).catch((err: unknown) => {
      this.#errors++;
      this.fireError(err, msg, this.#errors);
      throw err;
    });
  }

  /** Queues a frame of any JSON value, eg: an error response the guard writes itself. */
  writeRaw(message: unknown): Promise<void> {
    const data = frame(message);
    const next = this.#queue.then(async () => {
      // A reply to a call handled as the connection ended has nowhere to go, & nothing waits for it.
      if (this.#ended) return;
      await this.#stream.write(data);
    });
    this.#queue = next.catch(() => {});
    return next;
  }

  end(): void {
    if (this.#ended) return;
    this.#ended = true;
    void this.#queue.then(() => this.#stream.close?.());
  }
}

/**
 * FrameReader parses Content-Length frames & passes on only messages vscode-jsonrpc can handle. Content that isn't
 * JSON is answered with -32700, a batch or JSON that is neither a request, a notification nor a response with -32600,
 * both with a `null` id, & the connection is kept. A header without a Content-Length ends it with a ProtocolError.
 */
export class FrameReader extends AbstractMessageReader implements MessageReader {
  readonly #stream: Stream;
  readonly #writer: FrameWriter;
  #error: ProtocolError | undefined;
  #disposed = false;
  #input: AsyncIterator<Uint8Array | string> | undefined;
  // Messages passed to vscode-jsonrpc, & how many of those it has handled: it queues them, handling one per tick.
  #delivered = 0;
  #handled = 0;

  constructor(stream: Stream, writer: FrameWriter) {
    super();
    this.#stream = stream;
    this.#writer = writer;
  }

  /** Tells the reader vscode-jsonrpc handled a message it was given, see the connection's message strategy. */
  handled(): void {
    this.#handled++;
  }

  /** Why the stream ended, when it wasn't simply closed. */
  get error(): ProtocolError | undefined {
    return this.#error;
  }

  listen(callback: DataCallback): Disposable {
    void this.#read(callback);
    return Disposable.create(() => this.dispose());
  }

  /**
   * Stops reading, & releases the input, eg: so a process reading its stdin can exit. vscode-jsonrpc calls this as the
   * connection is disposed, rather than the Disposable listen returns.
   */
  override dispose(): void {
    if (this.#disposed) return;
    this.#disposed = true;
    void this.#input?.return?.()?.catch?.(() => {});
    super.dispose();
  }

  async #read(callback: DataCallback): Promise<void> {
    let buffer = new Uint8Array(0);
    try {
      this.#input = this.#stream.input[Symbol.asyncIterator]();
      for (;;) {
        const next = await this.#input.next();
        if (next.done || this.#disposed) break;
        const chunk = next.value;
        const bytes = typeof chunk === "string" ? encoder.encode(chunk) : chunk;
        const joined = new Uint8Array(buffer.byteLength + bytes.byteLength);
        joined.set(buffer, 0);
        joined.set(bytes, buffer.byteLength);
        buffer = joined;
        for (;;) {
          const parsed = nextFrame(buffer);
          if (!parsed) break;
          buffer = buffer.subarray(parsed.end);
          this.#handle(parsed.body, callback);
        }
      }
    } catch (err) {
      this.#error = err instanceof ProtocolError ? err : new ProtocolError(String(err));
      this.fireError(this.#error);
    }
    // A response read just before the stream ended is still in vscode-jsonrpc's queue, so it is handled before the
    // close fails every call still waiting. It may never queue a message it was given, eg: a request whose id another
    // still queued has, so the wait also ends once the queue makes no progress for a few ticks.
    for (let idle = 0; this.#handled < this.#delivered && !this.#disposed && idle < 10;) {
      const before = this.#handled;
      await new Promise((resolve) => setImmediate(resolve));
      idle = this.#handled === before ? idle + 1 : 0;
    }
    this.fireClose();
  }

  #handle(body: Uint8Array, callback: DataCallback): void {
    let message: unknown;
    try {
      message = JSON.parse(decoder.decode(body));
    } catch {
      void this.#answer(CODE_PARSE_ERROR, "parse error: the message isn't JSON");
      return;
    }
    if (Array.isArray(message)) {
      void this.#answer(CODE_INVALID_REQUEST, "invalid request: batches are not supported");
      return;
    }
    if ((message as { jsonrpc?: unknown } | null)?.jsonrpc !== "2.0") {
      void this.#answer(CODE_INVALID_REQUEST, `invalid request: "jsonrpc" must be "2.0"`);
      return;
    }
    if (!isMessage(message)) {
      void this.#answer(CODE_INVALID_REQUEST, "invalid request: neither a request, a notification nor a response");
      return;
    }
    // vscode-jsonrpc acts on $/cancelRequest itself, cancelling tokens this runtime never uses, & never queues it.
    if ((message as { method?: unknown }).method === "$/cancelRequest") return;
    this.#delivered++;
    callback(message as Message);
  }

  #answer(code: number, message: string): Promise<void> {
    return this.#writer.writeRaw({ jsonrpc: "2.0", id: null, error: { code, message } }).catch(() => {});
  }
}

/** The next whole frame in buffer, or undefined until more is read. Throws a ProtocolError on a bad header. */
function nextFrame(buffer: Uint8Array): { body: Uint8Array; end: number } | undefined {
  const headerEnd = indexOfCRLFCRLF(buffer);
  if (headerEnd < 0) {
    if (buffer.byteLength > 64 * 1024) throw new ProtocolError("a header part is over 64 KiB");
    return undefined;
  }
  const header = decoder.decode(buffer.subarray(0, headerEnd));
  let length: number | undefined;
  for (const line of header.split("\r\n")) {
    const colon = line.indexOf(":");
    if (colon < 0) throw new ProtocolError(`a header line has no ':': ${JSON.stringify(line)}`);
    if (line.slice(0, colon).trim().toLowerCase() === "content-length") {
      const value = line.slice(colon + 1).trim();
      if (!/^\d+$/.test(value)) throw new ProtocolError(`an invalid Content-Length: ${JSON.stringify(value)}`);
      length = Number(value);
    }
  }
  if (length === undefined) throw new ProtocolError("a header part has no Content-Length field");
  const start = headerEnd + 4;
  if (buffer.byteLength < start + length) return undefined;
  return { body: buffer.subarray(start, start + length), end: start + length };
}

function indexOfCRLFCRLF(buffer: Uint8Array): number {
  for (let i = 0; i + 3 < buffer.byteLength; i++) {
    if (buffer[i] === 13 && buffer[i + 1] === 10 && buffer[i + 2] === 13 && buffer[i + 3] === 10) return i;
  }
  return -1;
}

function isID(v: unknown): boolean {
  return typeof v === "string" || typeof v === "number";
}

/** Whether a JSON value is a request, a notification or a response, as vscode-jsonrpc can handle them. */
function isMessage(v: unknown): boolean {
  if (typeof v !== "object" || v === null) return false;
  const m = v as Record<string, unknown>;
  if (typeof m.method === "string") {
    if (m.id !== undefined && !isID(m.id)) return false;
    return m.params === undefined || typeof m.params === "object";
  }
  if (!("result" in m) && !("error" in m)) return false;
  return isID(m.id) || m.id === null;
}
