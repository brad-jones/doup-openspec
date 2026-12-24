// Streams from Node's (& Bun's) own: a process's stdio, a child process's pipes or an in-memory pair in tests.

import type { Stream } from "./framing.ts";

/**
 * A Stream reading input & writing output, eg: `fromNode(process.stdin, process.stdout)`. write may be given to write
 * through something other than output.write, eg: a saved copy of `process.stdout.write`.
 */
export function fromNode(
  input: AsyncIterable<Uint8Array | string>,
  output: NodeJS.WritableStream,
  write?: (data: Uint8Array, done: (err?: Error | null) => void) => void,
): Stream {
  return {
    input,
    write: (data) =>
      new Promise<void>((resolve, reject) => {
        const done = (err?: Error | null) => (err ? reject(err) : resolve());
        if (write) write(data, done);
        else output.write(data, done);
      }),
    close: () => {
      if (output !== process.stdout && output !== process.stderr) output.end();
    },
  };
}
