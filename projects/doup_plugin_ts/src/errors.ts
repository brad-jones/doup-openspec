// The plugin errors every role declares (ADR-0024), with a constructor per kind.

import type * as rpc from "@doup/jsonrpc";
import * as ecosystem from "../gen/ecosystem/bindings.ts";

/** The kinds of plugin error, as the documents name them. */
export type ErrorKind =
  | "InvalidConfig"
  | "InvalidInput"
  | "InvalidWorkspace"
  | "NotFound"
  | "Http"
  | "InvalidResponse"
  | "Io"
  | "Container"
  | "Unsupported"
  | "Other";

/** Each kind's declared error. Every role declares the same ones, with the same codes. */
export const errorKinds: Readonly<Record<ErrorKind, rpc.ErrorDecl>> = {
  InvalidConfig: ecosystem.ErrInvalidConfig,
  InvalidInput: ecosystem.ErrInvalidInput,
  InvalidWorkspace: ecosystem.ErrInvalidWorkspace,
  NotFound: ecosystem.ErrNotFound,
  Http: ecosystem.ErrHTTP,
  InvalidResponse: ecosystem.ErrInvalidResponse,
  Io: ecosystem.ErrIo,
  Container: ecosystem.ErrContainer,
  Unsupported: ecosystem.ErrUnsupported,
  Other: ecosystem.ErrOther,
};

/**
 * Returns the error to throw from a method to fail with a kind: its message only describes its own context, eg:
 * "failed to read apm.yml", & is the kind's message when empty, & causes are the messages of what caused it, outermost
 * first. An Error given as a cause adds its own message & those of its `cause` chain.
 */
export function pluginError(kind: ErrorKind, message?: string, ...causes: (string | Error)[]): rpc.RpcError {
  return errorKinds[kind].error(message || undefined, { causes: causes.flatMap(causeMessages) });
}

function causeMessages(cause: string | Error): string[] {
  const out: string[] = [];
  let next: unknown = cause;
  while (next !== undefined && next !== null) {
    if (typeof next === "string") {
      out.push(next);
      break;
    }
    if (next instanceof Error) {
      out.push(next.message);
      next = next.cause;
      continue;
    }
    out.push(String(next));
    break;
  }
  return out;
}

type Ctor = (message?: string, ...causes: (string | Error)[]) => rpc.RpcError;

export const invalidConfig: Ctor = (m, ...c) => pluginError("InvalidConfig", m, ...c);
export const invalidInput: Ctor = (m, ...c) => pluginError("InvalidInput", m, ...c);
export const invalidWorkspace: Ctor = (m, ...c) => pluginError("InvalidWorkspace", m, ...c);
export const notFound: Ctor = (m, ...c) => pluginError("NotFound", m, ...c);
export const httpError: Ctor = (m, ...c) => pluginError("Http", m, ...c);
export const invalidResponse: Ctor = (m, ...c) => pluginError("InvalidResponse", m, ...c);
export const ioError: Ctor = (m, ...c) => pluginError("Io", m, ...c);
export const containerError: Ctor = (m, ...c) => pluginError("Container", m, ...c);
export const unsupported: Ctor = (m, ...c) => pluginError("Unsupported", m, ...c);
export const otherError: Ctor = (m, ...c) => pluginError("Other", m, ...c);
