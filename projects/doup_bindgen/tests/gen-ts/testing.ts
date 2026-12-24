// An in-memory pair of streams, for the fixtures' tests.

import type { Stream } from "@doup/jsonrpc";

/** A one way pipe of bytes: what is written is read, until it is closed. */
export class Pipe implements AsyncIterable<Uint8Array> {
  #chunks: Uint8Array[] = [];
  #waiting: ((r: IteratorResult<Uint8Array>) => void) | undefined;
  #closed = false;

  write(data: Uint8Array): void {
    if (this.#closed) throw new Error("pipe closed");
    const w = this.#waiting;
    this.#waiting = undefined;
    if (w) w({ value: data, done: false });
    else this.#chunks.push(data);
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

/** Two streams connected to each other. */
export function pair(): { component: Stream; peer: Stream; close: () => void } {
  const toPeer = new Pipe();
  const toComponent = new Pipe();
  return {
    component: { input: toComponent, write: (d) => toPeer.write(d) },
    peer: { input: toPeer, write: (d) => toComponent.write(d) },
    close: () => {
      toPeer.close();
      toComponent.close();
    },
  };
}

export function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}
