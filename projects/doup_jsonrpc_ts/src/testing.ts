// Helpers for the runtime's tests: in-memory streams between two sides, & a raw side that reads & writes frames.

import { frame } from "./framing.ts";
import type { Stream } from "./framing.ts";

/** A one way pipe of bytes: what is written is read, until it is closed. */
export class Pipe implements AsyncIterable<Uint8Array> {
  #chunks: Uint8Array[] = [];
  #waiting: ((r: IteratorResult<Uint8Array>) => void) | undefined;
  #closed = false;

  write(data: Uint8Array): void {
    if (this.#closed) throw new Error("pipe closed");
    if (this.#waiting) {
      const w = this.#waiting;
      this.#waiting = undefined;
      w({ value: data, done: false });
    } else {
      this.#chunks.push(data);
    }
  }

  close(): void {
    this.#closed = true;
    this.#waiting?.({ value: undefined, done: true });
    this.#waiting = undefined;
  }

  [Symbol.asyncIterator](): AsyncIterator<Uint8Array> {
    return {
      next: () => {
        const chunk = this.#chunks.shift();
        if (chunk) return Promise.resolve({ value: chunk, done: false });
        if (this.#closed) return Promise.resolve({ value: undefined, done: true });
        return new Promise((resolve) => {
          this.#waiting = resolve;
        });
      },
    };
  }
}

/** Two streams connected to each other, & the pipes behind them. */
export function pair(): { a: Stream; b: Stream; aToB: Pipe; bToA: Pipe } {
  const aToB = new Pipe();
  const bToA = new Pipe();
  return {
    a: { input: bToA, write: (d) => aToB.write(d), close: () => aToB.close() },
    b: { input: aToB, write: (d) => bToA.write(d), close: () => bToA.close() },
    aToB,
    bToA,
  };
}

const decoder = new TextDecoder();

/** A side that speaks raw frames, to send what generated bindings never would & see exactly what is answered. */
export class RawSide {
  readonly #out: Pipe;
  readonly #messages: unknown[] = [];
  #waiters: (() => void)[] = [];
  readonly bytes: Uint8Array[] = [];

  constructor(input: AsyncIterable<Uint8Array>, out: Pipe) {
    this.#out = out;
    void this.#read(input);
  }

  async #read(input: AsyncIterable<Uint8Array>): Promise<void> {
    let buf = "";
    for await (const chunk of input) {
      this.bytes.push(chunk);
      buf += decoder.decode(chunk);
      for (;;) {
        const m = /^Content-Length: (\d+)\r\n\r\n/.exec(buf);
        if (!m) break;
        const start = m[0].length;
        const len = Number(m[1]);
        if (buf.length < start + len) break;
        this.#messages.push(JSON.parse(buf.slice(start, start + len)));
        buf = buf.slice(start + len);
        for (const w of this.#waiters.splice(0)) w();
      }
    }
  }

  send(message: unknown): void {
    this.#out.write(frame(message));
  }

  sendBody(body: string): void {
    this.#out.write(
      new TextEncoder().encode(`Content-Length: ${new TextEncoder().encode(body).byteLength}\r\n\r\n${body}`),
    );
  }

  sendBytes(text: string): void {
    this.#out.write(new TextEncoder().encode(text));
  }

  close(): void {
    this.#out.close();
  }

  /** Waits for the next message received. */
  async next(): Promise<Record<string, unknown>> {
    while (this.#messages.length === 0) {
      await new Promise<void>((resolve) => this.#waiters.push(resolve));
    }
    return this.#messages.shift() as Record<string, unknown>;
  }

  /** Waits for the response with id. */
  async response(id: number | string | null): Promise<Record<string, unknown>> {
    for (;;) {
      const i = this.#messages.findIndex((m) =>
        (m as Record<string, unknown>).id === id && !("method" in (m as object))
      );
      if (i >= 0) return this.#messages.splice(i, 1)[0] as Record<string, unknown>;
      await new Promise<void>((resolve) => this.#waiters.push(resolve));
    }
  }
}

export function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}
