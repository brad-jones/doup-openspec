# doup_jsonrpc

The runtime of the Go bindings [`doup_bindgen`](../doup_bindgen/) generates: a bidirectional JSON-RPC 2.0 connection
that speaks the extended OpenRPC standard's `stdio` + `content-length` + `json` protocol
([SPEC.md](../doup_openrpc/SPEC.md#protocol-object)). It wraps
[sourcegraph/jsonrpc2](https://github.com/sourcegraph/jsonrpc2), which matches responses to calls & handles calls
concurrently, & adds what the standard needs on top: its framing, a stream guard, dispatch, `_meta` & errors
([ADR-0021](../../docs/decisions/0021-generated-bindings-import-a-per-language-runtime-library.md)).

It is used through generated bindings, not on its own. Generated code declares the methods a side handles in a
`doupjsonrpc.Table`, & calls `doupjsonrpc.NewConn` from its `NewComponent` & `NewPeer` functions. A plugin, say, only
depends on this module & `jsonrpc2`, not on the generator or the document loader.

## Requirements

- The module must keep building with `CGO_ENABLED=0`. Tests may use cgo (eg: `-race`).

## A connection's lifecycle

```go
conn := plugin.NewComponent(doupjsonrpc.Stdio(), func(host plugin.Imports) plugin.Exports {
	return &ecosystem{host: host}
})
<-conn.Done()
log.Printf("the connection ended: %v", conn.Err())
```

- `NewConn(stream, newTable)` (through `NewComponent` or `NewPeer`) first calls `newTable` with the connection, so the
  handlers it builds can make calls on it, then starts reading. Each incoming call is handled in its own goroutine, so a
  handler may call the other side & wait for its answer, & calls may finish in any order.
- `Call(ctx, method, params, result)` waits for the result. Cancelling `ctx` stops waiting: the call fails with `ctx`'s
  error, & a response arriving later is ignored. `Notify` returns once the notification is sent.
- `params` is `nil` for none, a `doupjsonrpc.Positional` to pass them by position, or else a value encoded as a JSON
  object to pass them by name. A call without params & without `_meta` sends no `params` member.
- `Done()` is closed when the connection ends, & `Err()` says why: `ErrClosed` after `Close()`, `io.EOF` when the other
  side closed it (eg: its process exited), a `*ProtocolError` when it broke the framing, or the stream's own error.
- When the connection ends, every call still waiting fails with an error wrapping both `ErrClosed` & that reason, &
  every handler still running has its `ctx` cancelled.

## Stdio & the stdout rule

`doupjsonrpc.Stdio()` is the process's standard input & output as one stream, for a component its peer started. With
`transport: stdio`, the component's standard output must carry nothing but framed messages, so:

- the runtime never writes anything to stdout other than messages;
- a component must never write to stdout itself, eg: with `fmt.Println`. Write diagnostics to stderr, which isn't part
  of the protocol.

The peer side can talk over any stream, eg: the stdin & stdout of a process or container it started, joined into one
`io.ReadWriteCloser`.

## `_meta`

Every call passing params by name may carry `params._meta`, protocol metadata such as W3C trace context
([ADR-0015](../../docs/decisions/0015-carry-trace-context-in-a-reserved-meta-parameter.md)).

- **Receiving**: `_meta` is removed from the params before they are decoded, even for a method without params, & put in
  the handler's `ctx`. `doupjsonrpc.MetaFrom(ctx)` reads it.
- **Sending**: `doupjsonrpc.WithMeta(ctx, m)` sets the `_meta` of the calls made with `ctx`, merged into their params. A
  call made with a handler's `ctx` carries the `traceparent` & `tracestate` of the call being handled by default, but
  not its other members. A call passing params by position never carries `_meta`.

Filling `_meta` from OpenTelemetry spans, & reading it back into them, is left to the SDK & host.

## Errors

- A handler returns a `*doupjsonrpc.Error` to answer with that error's code, message & data. Generated bindings declare
  each error a method may return as one, eg: `plugin.ErrInvalidWorkspace`, & `ErrInvalidWorkspace.WithData(v)` adds
  data. On the caller's side, `errors.Is(err, plugin.ErrInvalidWorkspace)` matches by code.
- Any other error is answered with code `-32603` (Internal error) & **the error's text as the message**. The other side
  sees that text, so a handler facing an untrusted peer, eg: a host handling a plugin's calls, must return
  `*doupjsonrpc.Error` values or errors whose text is safe to share. A panicking handler is answered the same way.
- An error from a notification's handler can't be answered, so it goes to `WithErrorHandler`, which writes to stderr by
  default.
- The runtime answers calls it can't hand to a handler itself: `-32601` (Method not found) for an unknown method,
  `-32600` (Invalid Request) for a request for a notification method, & `-32602` (Invalid params) for params in a
  structure the method doesn't accept, a missing required param or params that don't decode. Such notifications are
  ignored, as notifications are never answered.

## The stream guard

`jsonrpc2` closes the connection when it reads content it can't classify, eg: a batch, `{}` or a non-string `method`.
SPEC.md wants an error response with a `null` id, & the connection kept. So the runtime frames messages itself, & checks
each message's content before `jsonrpc2` sees it:

- content that isn't JSON is answered with `-32700` (Parse error);
- a batch (a JSON array) is answered with one `-32600` (Invalid Request), & none of its requests is handled;
- JSON that isn't a well-formed JSON-RPC 2.0 request, notification or response is answered with `-32600`. That includes
  a missing or wrong `"jsonrpc": "2.0"`, & an id `jsonrpc2` can't read: anything but a string or a non-negative integer;
- a response with a `null` id, which answers no call, is dropped.

Each answer has a `null` id & is written under the same lock as every other message, & the stream then reads on.

Broken framing can't be recovered from, as the next message's start is unknown. A header part without a valid
`Content-Length`, a header field not ending in `\r\n`, or a stream ending inside a message ends the connection, with a
`*ProtocolError` as the reason. Header fields other than `Content-Length` are ignored.

## The version guard

The runtime exports `const GeneratedCodeVersion1 = true`, & generated code references it. Bindings generated for a
runtime that doesn't match fail to build, rather than misbehave at run time. A change to the runtime that generated code
must follow adds `GeneratedCodeVersion2`, & the generator then references that instead.

## Testing

`pixi run -- task test:unit` runs this module's unit tests, over `net.Pipe`, with hand-built method tables. They cover
every `bindings/calls` behavior the runtime owns: framing, the stream guard, dispatch, `_meta`, concurrency,
cancellation & the end of a connection. `projects/doup_bindgen/tests` then drives the runtime through generated code.
