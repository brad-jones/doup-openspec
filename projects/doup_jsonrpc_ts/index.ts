// The TypeScript runtime of doup_bindgen's generated bindings (ADR-0021, ADR-0066). Generated code imports it as a
// namespace: `import * as rpc from "@doup/jsonrpc"`. See README.md.

export {
  type CallContext,
  type CallOptions,
  Conn,
  type ConnOptions,
  discoverMethod,
  GeneratedCodeVersion1,
  type Handled,
  type Meta,
  type MethodDesc,
  type ParamDesc,
  requireHandlers,
  requireVersion,
  serve,
  type Table,
} from "./src/conn.ts";
export {
  CODE_INTERNAL_ERROR,
  CODE_INVALID_PARAMS,
  CODE_INVALID_REQUEST,
  CODE_METHOD_NOT_FOUND,
  CODE_PARSE_ERROR,
  ConnectionClosedError,
  ErrorDecl,
  ProtocolError,
  RpcError,
} from "./src/errors.ts";
export { frame, type Stream } from "./src/framing.ts";
export { fromNode } from "./src/stream.ts";
export {
  any,
  boolean,
  CheckError,
  decode,
  encode,
  enumOf,
  field,
  type FieldDesc,
  integer,
  list,
  map,
  nul,
  nullable,
  number,
  raw,
  record,
  ref,
  string,
  type TypeDesc,
  union,
} from "./src/types.ts";
