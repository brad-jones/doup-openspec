// Type descriptors: plain data describing each type of the generated bindings, which this module checks values against
// as they are decoded & encoded, as TypeScript's own types are erased at run time. See ADR-0067.

/** A description of a type, as the generated bindings declare it. */
export type TypeDesc =
  | { readonly kind: "string" }
  | { readonly kind: "integer" }
  | { readonly kind: "number" }
  | { readonly kind: "boolean" }
  | { readonly kind: "any" }
  | { readonly kind: "raw" }
  | { readonly kind: "null" }
  | { readonly kind: "list"; readonly elem: TypeDesc }
  | { readonly kind: "map"; readonly elem: TypeDesc }
  | { readonly kind: "nullable"; readonly of: TypeDesc }
  | { readonly kind: "ref"; readonly get: () => TypeDesc }
  | RecordDesc
  | EnumDesc
  | UnionDesc;

/** A record: an object with known members. */
export interface RecordDesc {
  readonly kind: "record";
  readonly name: string;
  readonly fields: readonly FieldDesc[];
  /** Set on a variant of a tagged union: the tag it always encodes, though it has no member for it. */
  readonly impliedTag?: { readonly name: string; readonly value: string };
}

/** A member of a record. */
export interface FieldDesc {
  readonly name: string;
  readonly type: TypeDesc;
  readonly required: boolean;
}

/** A string enum. */
export interface EnumDesc {
  readonly kind: "enum";
  readonly name: string;
  readonly values: readonly string[];
}

/** A tagged union of records, told apart by the string member `tag`. */
export interface UnionDesc {
  readonly kind: "union";
  readonly name: string;
  readonly tag: string;
  readonly variants: Readonly<Record<string, TypeDesc>>;
}

export const string: TypeDesc = { kind: "string" };
export const integer: TypeDesc = { kind: "integer" };
export const number: TypeDesc = { kind: "number" };
export const boolean: TypeDesc = { kind: "boolean" };
/** Any JSON value. */
export const any: TypeDesc = { kind: "any" };
/** A JSON value outside the generator's supported subset, left as is. */
export const raw: TypeDesc = { kind: "raw" };
/** Only `null`. */
export const nul: TypeDesc = { kind: "null" };

export function list(elem: TypeDesc): TypeDesc {
  return { kind: "list", elem };
}

export function map(elem: TypeDesc): TypeDesc {
  return { kind: "map", elem };
}

export function nullable(of: TypeDesc): TypeDesc {
  return { kind: "nullable", of };
}

/** A reference to a named type, resolved when a value is checked, so types may refer to each other or themselves. */
export function ref(get: () => TypeDesc): TypeDesc {
  return { kind: "ref", get };
}

export function field(name: string, type: TypeDesc, required: boolean): FieldDesc {
  return { name, type, required };
}

export function record(name: string, fields: readonly FieldDesc[], impliedTag?: RecordDesc["impliedTag"]): TypeDesc {
  return impliedTag ? { kind: "record", name, fields, impliedTag } : { kind: "record", name, fields };
}

export function enumOf(name: string, values: readonly string[]): TypeDesc {
  return { kind: "enum", name, values };
}

export function union(name: string, tag: string, variants: Readonly<Record<string, TypeDesc>>): TypeDesc {
  return { kind: "union", name, tag, variants };
}

/** A value that doesn't match its type, at `path` (eg: `$.occurrences[0].lockPath`). */
export class CheckError extends Error {
  readonly path: string;
  readonly reason: string;

  constructor(path: string, reason: string) {
    super(`${path}: ${reason}`);
    this.name = "CheckError";
    this.path = path;
    this.reason = reason;
  }
}

/**
 * Decodes a value received as JSON: checks it against its type & returns it as the bindings' types hold it. Unknown
 * record members are dropped, & an optional member that is `null` becomes missing. Throws a CheckError on a mismatch.
 */
export function decode(type: TypeDesc, value: unknown, path = "$"): unknown {
  return walk(type, value, path, "decode");
}

/**
 * Encodes a value to send as JSON: checks it against its type & returns the JSON value, with every optional member
 * without a value left out & every implied tag written. Throws a CheckError on a mismatch.
 */
export function encode(type: TypeDesc, value: unknown, path = "$"): unknown {
  return walk(type, value, path, "encode");
}

type Mode = "decode" | "encode";

function walk(type: TypeDesc, value: unknown, path: string, mode: Mode): unknown {
  switch (type.kind) {
    case "string":
      if (typeof value !== "string") throw new CheckError(path, `${describe(value)} isn't a string`);
      return value;
    case "boolean":
      if (typeof value !== "boolean") throw new CheckError(path, `${describe(value)} isn't a boolean`);
      return value;
    case "number":
      if (typeof value !== "number" || !Number.isFinite(value)) {
        throw new CheckError(path, `${describe(value)} isn't a number`);
      }
      return value;
    case "integer":
      if (typeof value !== "number" || !Number.isInteger(value)) {
        throw new CheckError(path, `${describe(value)} isn't an integer`);
      }
      return value;
    case "any":
    case "raw":
      if (value === undefined) throw new CheckError(path, "a JSON value is missing");
      return value;
    case "null":
      if (value !== null) throw new CheckError(path, `${describe(value)} isn't null`);
      return null;
    case "nullable":
      return value === null ? null : walk(type.of, value, path, mode);
    case "ref":
      return walk(type.get(), value, path, mode);
    case "list": {
      if (!Array.isArray(value)) throw new CheckError(path, `${describe(value)} isn't a list`);
      return value.map((item, i) => walk(type.elem, item, `${path}[${i}]`, mode));
    }
    case "map": {
      const obj = object(value, path, "a map");
      const out: Record<string, unknown> = {};
      for (const [k, v] of Object.entries(obj)) {
        setOwn(out, k, walk(type.elem, v, `${path}[${JSON.stringify(k)}]`, mode));
      }
      return out;
    }
    case "enum":
      if (typeof value !== "string" || !type.values.includes(value)) {
        throw new CheckError(
          path,
          `${describe(value)} isn't a ${type.name}, one of ${type.values.map((v) => JSON.stringify(v)).join(", ")}`,
        );
      }
      return value;
    case "record":
      return walkRecord(type, value, path, mode);
    case "union":
      return walkUnion(type, value, path, mode);
  }
}

function walkRecord(type: RecordDesc, value: unknown, path: string, mode: Mode): Record<string, unknown> {
  const obj = object(value, path, `a ${type.name}`);
  const out: Record<string, unknown> = {};
  const tag = type.impliedTag;
  if (tag) {
    const got = own(obj, tag.name);
    if (mode === "decode" && got !== undefined && got !== tag.value) {
      throw new CheckError(`${path}.${tag.name}`, `${describe(got)} isn't ${JSON.stringify(tag.value)}`);
    }
    if (mode === "encode") setOwn(out, tag.name, tag.value);
  }
  for (const f of type.fields) {
    const v = own(obj, f.name);
    const at = `${path}.${f.name}`;
    if (v === undefined || (v === null && !f.required)) {
      if (f.required) throw new CheckError(at, `the required member ${f.name} is missing`);
      continue;
    }
    setOwn(out, f.name, walk(f.type, v, at, mode));
  }
  return out;
}

function walkUnion(type: UnionDesc, value: unknown, path: string, mode: Mode): Record<string, unknown> {
  const obj = object(value, path, `a ${type.name}`);
  const tag = own(obj, type.tag);
  const at = `${path}.${type.tag}`;
  if (typeof tag !== "string") {
    throw new CheckError(
      at,
      `the tag ${type.tag} of a ${type.name} is ${tag === undefined ? "missing" : "not a string"}`,
    );
  }
  const variant = Object.hasOwn(type.variants, tag) ? type.variants[tag] : undefined;
  if (!variant) {
    throw new CheckError(
      at,
      `${JSON.stringify(tag)} is no variant of ${type.name}, whose tag ${type.tag} is one of ${
        Object.keys(type.variants).map((v) => JSON.stringify(v)).join(", ")
      }`,
    );
  }
  const out = walk(variant, obj, path, mode) as Record<string, unknown>;
  return { [type.tag]: tag, ...out };
}

/**
 * Sets obj's own member name to value, defined rather than assigned, so a name such as `__proto__` is a member like
 * any other, never the object's prototype.
 */
export function setOwn(obj: Record<string, unknown>, name: string, value: unknown): void {
  Object.defineProperty(obj, name, { value, enumerable: true, writable: true, configurable: true });
}

/** A member of obj, only when obj has it itself, so eg: `toString` isn't read from Object.prototype. */
export function own(obj: Record<string, unknown>, name: string): unknown {
  return Object.hasOwn(obj, name) ? obj[name] : undefined;
}

function object(value: unknown, path: string, what: string): Record<string, unknown> {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new CheckError(path, `${describe(value)} isn't ${what}`);
  }
  return value as Record<string, unknown>;
}

function describe(value: unknown): string {
  if (value === undefined) return "nothing";
  if (value === null) return "null";
  if (Array.isArray(value)) return "a list";
  if (typeof value === "object") return "an object";
  const s = JSON.stringify(value);
  return s.length > 40 ? `${s.slice(0, 37)}...` : s;
}
