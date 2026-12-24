# @doup/jsonrpc

The TypeScript runtime of the bindings `doup_bindgen` generates with `--target typescript`, as `doup_jsonrpc` is for Go
([ADR-0021](../../docs/decisions/0021-generated-bindings-import-a-per-language-runtime-library.md),
[ADR-0066](../../docs/decisions/0066-generate-typescript-bindings-checked-at-run-time-over-a-vscode-jsonrpc-runtime.md)).
Generated code imports it as a namespace, `import * as rpc from "@doup/jsonrpc"`, & a plugin author never needs to: the
SDK, [`@doup/plugin`](../doup_plugin_ts/README.md), wraps it.

It is a Bun workspace package, not published. Its only dependency is
[vscode-jsonrpc](https://www.npmjs.com/package/vscode-jsonrpc), which it wraps (ADR-0008) for matching responses to
requests, & it closes that library's gaps against the `bindings/calls` spec.

## What it does

- **Framing**: Content-Length frames ([ADR-0009](../../docs/decisions/0009-use-content-length-framing.md)), read by its
  own `FrameReader` & written whole, one frame per `write`, by its own `FrameWriter`.
- **The stream guard**: content that isn't JSON is answered with `-32700`, a batch or JSON that is neither a request, a
  notification nor a response with `-32600`, both with a `null` id, & the connection is kept. A header part without a
  `Content-Length` ends the connection with a `ProtocolError`. The guard's answers go through the same writer as
  everything else, so they never land inside another frame.
- **Dispatch** (`serve`, `Conn`): every incoming call is routed by the generated method table. An unknown method is
  `-32601`, a request for a notification `-32600` & a notification for a request ignored. Params are taken by name or by
  position as the method says, `_meta` is split out & given to the handler, & the params are checked against their types
  (`-32602` when they don't match). A thrown `RpcError` is answered with its code, message & data, anything else with
  `-32603` & the error's own message. `rpc.discover` is answered with the document when the table has one.
- **Calls** (`Conn.call`, `Conn.notify`): params are checked & encoded, sent by name (with `_meta`, by default the trace
  context of the call being handled, through `AsyncLocalStorage`) or by position (never with `_meta`). A result is
  checked against its type. A request whose result is always null resolves to `undefined`. `CallOptions.signal` stops
  waiting, failing with the signal's reason, & a late answer is ignored.
- **The end**: when the stream ends, or `close()` is called, every waiting call fails with a `ConnectionClosedError`,
  every running handler's `ctx.signal` fires & `conn.closed` resolves, with `undefined` when the other side closed it or
  the `ProtocolError` that ended it.
- **Type descriptors** (`types.ts`): `string`, `integer`, `number`, `boolean`, `any`, `raw`, `nul`, `list`, `map`,
  `nullable`, `ref`, `record`, `enumOf` & `union` describe the bindings' types as data, & `decode` & `encode` check
  values against them, naming the path to a mismatch (eg: `$.occurrences[0].lockPath: 1 isn't a string`). Decoding drops
  unknown record members & reads an optional `null` as missing. Encoding leaves out optional members without a value &
  writes a union variant's implied tag.
- **Errors**: `RpcError` (any error response), `ErrorDecl` (an error a document declares, with `error()` to throw it &
  `is()` to match it), `ConnectionClosedError` & `ProtocolError`.
- **The version guard**: `GeneratedCodeVersion1`, which generated code references, & `requireVersion`, which it calls as
  it loads, so bindings & a runtime that don't match fail to type check & to load.

vscode-jsonrpc's own reports, eg: a response without an id, go to standard error directly, never through `console`, as
the SDK sends `console` to the host.

## Tests

`bun test projects/doup_jsonrpc_ts` (part of `task test:unit`) covers each `bindings/calls` behavior over in-memory
streams, & each type mapping row. `task lint` type checks it in strict mode (`tsc --noEmit -p
projects/doup_jsonrpc_ts`).
