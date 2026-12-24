// doup's TypeScript plugin SDK: a script implements a plugin role's methods & serves them with serveEcosystem,
// servePlatform or serveNotes. See README.md.

import { guardStdout } from "./src/stdio.ts";

// From the SDK's import on, nothing the script writes reaches standard output, which belongs to the protocol.
guardStdout();

export {
  containerError,
  type ErrorKind,
  errorKinds,
  httpError,
  invalidConfig,
  invalidInput,
  invalidResponse,
  invalidWorkspace,
  ioError,
  notFound,
  otherError,
  pluginError,
  unsupported,
} from "./src/errors.ts";
export {
  type EcosystemContext,
  type EcosystemPlugin,
  logger,
  type NotesContext,
  type NotesPlugin,
  optionalMethods,
  type PlatformContext,
  type PlatformPlugin,
  type PluginContext,
  serveEcosystem,
  serveNotes,
  type ServeOptions,
  servePlatform,
} from "./src/serve.ts";
export { RpcError } from "@doup/jsonrpc";
/** The ecosystem role's types & errors, eg: `ecosystem.Dependency` & `ecosystem.ErrRunExited`. */
export * as ecosystem from "./gen/ecosystem/bindings.ts";
/** The platform role's types & errors, eg: `platform.PullRequest`. */
export * as platform from "./gen/platform/bindings.ts";
/** The notes role's types & errors, eg: `notes.ReleaseNote`. */
export * as notes from "./gen/notes/bindings.ts";
