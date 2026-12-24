// Serving a plugin role on standard input & output: the script implements the role's methods, the SDK does the rest.

import * as rpc from "@doup/jsonrpc";
import * as ecosystem from "../gen/ecosystem/bindings.ts";
import * as notes from "../gen/notes/bindings.ts";
import * as platform from "../gen/platform/bindings.ts";
import { unsupported } from "./errors.ts";
import { protocolWrite, setConsoleSink, toStderr } from "./stdio.ts";
import type { Level } from "./stdio.ts";

/** What a method is given about the call it handles: the host's methods, its signal & its `_meta`. */
export type PluginContext<Host> = rpc.CallContext & {
  /** The host's methods, eg: `ctx.host.hostVersion()`. Calls carry the trace context of the call being handled. */
  readonly host: Host;
};

export type EcosystemContext = PluginContext<ecosystem.ImportsClient>;
export type PlatformContext = PluginContext<platform.ImportsClient>;
export type NotesContext = PluginContext<notes.ImportsClient>;

/** An ecosystem plugin: every export, but `resolveSources`, which fails as "unsupported" when left out. */
export type EcosystemPlugin =
  & Omit<ecosystem.Exports<EcosystemContext>, "resolveSources">
  & Partial<Pick<ecosystem.Exports<EcosystemContext>, "resolveSources">>;

/** A platform plugin: every export, but `inspectBranches`, which fails as "unsupported" when left out. */
export type PlatformPlugin =
  & Omit<platform.Exports<PlatformContext>, "inspectBranches">
  & Partial<Pick<platform.Exports<PlatformContext>, "inspectBranches">>;

/** A notes plugin: every export. */
export type NotesPlugin = notes.Exports<NotesContext>;

/** The methods each role's documents call optional, filled with an "unsupported" error when left out. */
export const optionalMethods = {
  ecosystem: ["resolveSources"],
  platform: ["inspectBranches"],
  notes: [],
} as const;

/** Options of serving, for tests: by default a role is served on the process's own standard input & output. */
export interface ServeOptions {
  /** The stream to serve on instead, which leaves the console & the process alone. */
  stream?: rpc.Stream;
}

/** The host.log of the connection being served, for the logger & the console. */
type HostLog = (level: Level, message: string, attributes?: Record<string, unknown>) => void;

let hostLog: HostLog | undefined;

/** Sends a record to the host's `host.log`, or to standard error when no role is served. */
export function log(level: Level, message: string, attributes?: Record<string, unknown>): void {
  if (hostLog) hostLog(level, message, attributes);
  else toStderr(`${level}: ${message}${attributes ? ` ${JSON.stringify(attributes)}` : ""}`);
}

/** A logger that sends its records to the host as `host.log`, carrying the trace context of the call being handled. */
export const logger = {
  debug: (message: string, attributes?: Record<string, unknown>) => log("debug", message, attributes),
  info: (message: string, attributes?: Record<string, unknown>) => log("info", message, attributes),
  warn: (message: string, attributes?: Record<string, unknown>) => log("warn", message, attributes),
  error: (message: string, attributes?: Record<string, unknown>) => log("error", message, attributes),
};

interface Role<Plugin, Exports, Imports extends { hostLog(params: never): Promise<void> }> {
  name: string;
  optional: readonly string[];
  newComponent: (
    stream: rpc.Stream,
    make: (imports: Imports) => Exports,
    options: { context: (call: rpc.CallContext, imports: Imports) => rpc.CallContext },
  ) => rpc.Conn;
  plugin: Plugin;
}

function serve<Plugin extends object, Exports, Imports extends { hostLog(params: never): Promise<void> }>(
  role: Role<Plugin, Exports, Imports>,
  options: ServeOptions,
): rpc.Conn {
  const stdio = options.stream === undefined;
  const stream = options.stream ?? rpc.fromNode(process.stdin, process.stdout, (data, done) => {
    protocolWrite(data, (err) => done(err));
  });

  // The optional methods a plugin leaves out fail as "unsupported", which the host reads as not implemented. The
  // plugin is wrapped, never copied, so a class instance keeps its prototype's methods & is their `this`. The proxy's
  // target is an empty facade, not the plugin, so a frozen plugin's properties don't bind what the proxy may return.
  const plugin = role.plugin as Record<string | symbol, unknown>;
  const defaults: Record<string, () => never> = {};
  for (const name of role.optional) {
    defaults[name] = () => {
      throw unsupported(`the ${role.name} plugin doesn't implement ${name}`);
    };
  }
  const exports = new Proxy<Record<string | symbol, unknown>>(
    {},
    {
      get(_facade, prop) {
        const value = Reflect.get(plugin, prop, plugin);
        if (typeof value === "function") return (value as (...args: unknown[]) => unknown).bind(plugin);
        if (typeof prop === "string" && Object.hasOwn(defaults, prop)) return defaults[prop];
        return value;
      },
    },
  );

  let conn: rpc.Conn;
  try {
    conn = role.newComponent(stream, (imports) => {
      hostLog = (level, message, attributes) => {
        const params = attributes === undefined ? { level, message } : { level, message, attributes };
        (imports.hostLog as (p: unknown) => Promise<void>)(params).catch((err: unknown) => {
          toStderr(`${level}: ${message} (host.log failed: ${(err as Error)?.message ?? String(err)})`);
        });
      };
      return exports as Exports;
    }, { context: (call, imports) => ({ ...call, host: imports }) });
  } catch (err) {
    if (!stdio) throw err;
    toStderr(`doup plugin: ${(err as Error).message}`);
    process.exit(1);
  }

  if (stdio) {
    setConsoleSink((level, message) => log(level, message));
    void conn.closed.then((reason) => {
      setConsoleSink(undefined);
      if (reason) toStderr(`doup plugin: the connection ended: ${reason.message}`);
      process.exit(reason ? 1 : 0);
    });
  }
  return conn;
}

/**
 * Serves an ecosystem plugin on the process's standard input & output, until the host closes it, when the process exits
 * with status 0. Each method is given its params, checked, & a context holding the host's methods. A plugin without
 * every method but `resolveSources` makes the process exit with status 1, naming the first one missing.
 */
export function serveEcosystem(plugin: EcosystemPlugin, options: ServeOptions = {}): rpc.Conn {
  return serve({
    name: "ecosystem",
    optional: optionalMethods.ecosystem,
    newComponent: ecosystem.newComponent as Role<EcosystemPlugin, unknown, ecosystem.ImportsClient>["newComponent"],
    plugin,
  }, options);
}

/** Serves a platform plugin, as serveEcosystem does an ecosystem plugin. `inspectBranches` may be left out. */
export function servePlatform(plugin: PlatformPlugin, options: ServeOptions = {}): rpc.Conn {
  return serve({
    name: "platform",
    optional: optionalMethods.platform,
    newComponent: platform.newComponent as Role<PlatformPlugin, unknown, platform.ImportsClient>["newComponent"],
    plugin,
  }, options);
}

/** Serves a notes plugin, as serveEcosystem does an ecosystem plugin. */
export function serveNotes(plugin: NotesPlugin, options: ServeOptions = {}): rpc.Conn {
  return serve({
    name: "notes",
    optional: optionalMethods.notes,
    newComponent: notes.newComponent as Role<NotesPlugin, unknown, notes.ImportsClient>["newComponent"],
    plugin,
  }, options);
}
