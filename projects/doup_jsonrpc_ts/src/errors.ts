// JSON-RPC errors: the standard codes, errors carried in responses, & the errors of the connection itself.

export const CODE_PARSE_ERROR = -32700;
export const CODE_INVALID_REQUEST = -32600;
export const CODE_METHOD_NOT_FOUND = -32601;
export const CODE_INVALID_PARAMS = -32602;
export const CODE_INTERNAL_ERROR = -32603;

/** An error response: a handler throws one to answer with its code, message & data, & a call rejects with one. */
export class RpcError extends Error {
  readonly code: number;
  readonly data: unknown;

  constructor(code: number, message: string, data?: unknown) {
    super(message);
    this.name = "RpcError";
    this.code = code;
    this.data = data;
  }
}

/** An error a document declares, as the generated bindings name it, eg: `ErrNotFound`. */
export class ErrorDecl {
  readonly code: number;
  readonly message: string;
  /** The `data` the document declares for it, if any, used when none is given. */
  readonly data: unknown;

  constructor(code: number, message: string, data?: unknown) {
    this.code = code;
    this.message = message;
    this.data = data;
  }

  /** The error to throw from a handler, with the declared message unless another is given, & optional data. */
  error(message?: string, data?: unknown): RpcError {
    return new RpcError(this.code, message ?? this.message, data ?? this.data);
  }

  /** Whether err is this error, ie: an RpcError with its code. */
  is(err: unknown): err is RpcError {
    return err instanceof RpcError && err.code === this.code;
  }
}

/** The connection ended while a call was waiting, or a call was made on a closed connection. */
export class ConnectionClosedError extends Error {
  constructor(reason?: Error) {
    super(reason ? `the connection closed: ${reason.message}` : "the connection closed", { cause: reason });
    this.name = "ConnectionClosedError";
  }
}

/** The stream broke the framing, eg: a header part without a Content-Length, which ends the connection. */
export class ProtocolError extends Error {
  constructor(reason: string) {
    super(`jsonrpc protocol error: ${reason}`);
    this.name = "ProtocolError";
  }
}
