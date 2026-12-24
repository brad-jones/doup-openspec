// Standard output belongs to the protocol: from the SDK's import on, nothing a script writes reaches it but the frames
// the SDK writes itself. See the plugin-sdk/typescript spec & design D4 of add-typescript-script-plugins.

import { format } from "node:util";

type Write = typeof process.stdout.write;

/** Writes to the real standard output, for the protocol only. */
export const protocolWrite: Write = process.stdout.write.bind(process.stdout);

const stderrWrite: Write = process.stderr.write.bind(process.stderr);

/** The console's levels, as `host.log` names them. */
export type Level = "debug" | "info" | "warn" | "error";

/** A sink for a console message, once serving has started: `host.log`, by default standard error. */
let sink: ((level: Level, message: string) => void) | undefined;

/** Writes a line to standard error, never through the console, so it can't loop back into `host.log`. */
export function toStderr(line: string): void {
  stderrWrite(line.endsWith("\n") ? line : `${line}\n`);
}

/** Sends console messages to sink, eg: to `host.log` once serving has started. */
export function setConsoleSink(s: ((level: Level, message: string) => void) | undefined): void {
  sink = s;
}

let installed = false;

/**
 * Replaces `process.stdout.write`, & `console.debug`, `log`, `info`, `warn` & `error`, so what they write goes to
 * standard error until serving starts, & then to the sink set with setConsoleSink.
 */
export function guardStdout(): void {
  if (installed) return;
  installed = true;
  process.stdout.write =
    ((chunk: unknown, ...rest: unknown[]) => (stderrWrite as (...args: unknown[]) => boolean)(chunk, ...rest)) as Write;
  const levels: [string, Level][] = [
    ["debug", "debug"],
    ["log", "info"],
    ["info", "info"],
    ["warn", "warn"],
    ["error", "error"],
  ];
  for (const [method, level] of levels) {
    (console as unknown as Record<string, unknown>)[method] = (...args: unknown[]) => {
      const message = format(...args);
      if (sink) sink(level, message);
      else toStderr(message);
    };
  }
}
