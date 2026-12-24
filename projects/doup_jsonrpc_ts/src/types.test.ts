import { describe, expect, test } from "bun:test";
import {
  any,
  boolean,
  CheckError,
  decode,
  encode,
  enumOf,
  field,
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
  union,
} from "./types.ts";
import type { TypeDesc } from "./types.ts";

function failure(f: () => unknown): CheckError {
  try {
    f();
  } catch (err) {
    if (err instanceof CheckError) return err;
    throw err;
  }
  throw new Error("expected a CheckError");
}

const Occurrence = record("Occurrence", [
  field("manifestPath", string, true),
  field("lockPath", string, false),
  field("currentVersion", string, true),
]);

const Dependency = record("Dependency", [
  field("name", string, true),
  field("registry", nullable(string), true),
  field("occurrences", list(ref(() => Occurrence)), true),
]);

const Azure: TypeDesc = record("OIDCCredentialAzure", [field("tenantId", string, true)], {
  name: "provider",
  value: "azure",
});
const Aws: TypeDesc = record("OIDCCredentialAws", [field("roleArn", string, true)], { name: "provider", value: "aws" });
const OIDCCredential = union("OIDCCredential", "provider", { azure: Azure, aws: Aws });

describe("scalars", () => {
  test("each accepts its own type", () => {
    expect(decode(string, "a")).toBe("a");
    expect(decode(integer, 3)).toBe(3);
    expect(decode(number, 1.5)).toBe(1.5);
    expect(decode(boolean, false)).toBe(false);
  });

  test("an integer must be whole", () => {
    expect(failure(() => decode(integer, 1.5)).message).toContain("isn't an integer");
  });

  test("a string must be a string", () => {
    const err = failure(() => decode(record("R", [field("name", string, true)]), { name: 1 }));
    expect(err.path).toBe("$.name");
    expect(err.message).toContain("isn't a string");
  });
});

describe("lists, maps, enums, any & null", () => {
  test("list items are checked with their path", () => {
    expect(failure(() => decode(list(string), ["a", 2])).path).toBe("$[1]");
  });

  test("map values are checked", () => {
    expect(decode(map(integer), { a: 1 })).toEqual({ a: 1 });
    expect(failure(() => decode(map(integer), { a: "x" })).path).toBe('$["a"]');
  });

  test("a map keeps special keys such as __proto__ as entries", () => {
    const value = JSON.parse('{"__proto__": {"polluted": true}, "a": {"b": 1}}');
    for (const mode of [decode, encode]) {
      const out = mode(map(any), value) as Record<string, unknown>;
      expect(Object.keys(out)).toEqual(["__proto__", "a"]);
      expect(Object.getPrototypeOf(out)).toBe(Object.prototype);
      expect(JSON.parse(JSON.stringify(out))).toEqual(value);
    }
  });

  test("an enum only takes its values", () => {
    const Level = enumOf("Level", ["debug", "info"]);
    expect(decode(Level, "info")).toBe("info");
    expect(failure(() => decode(Level, "trace")).message).toContain("isn't a Level");
  });

  test("any & raw take any JSON value", () => {
    expect(decode(any, { a: [1] })).toEqual({ a: [1] });
    expect(decode(raw, "x")).toBe("x");
  });

  test("null only takes null", () => {
    expect(decode(nul, null)).toBeNull();
    expect(encode(record("R", [field("n", nul, true)]), { n: null })).toEqual({ n: null });
    expect(failure(() => decode(nul, 0)).message).toContain("isn't null");
  });
});

describe("records", () => {
  test("an optional member left out is missing, distinct from an empty string", () => {
    const v = decode(Occurrence, { manifestPath: "Cargo.toml", currentVersion: "1.0.0" }) as Record<string, unknown>;
    expect("lockPath" in v).toBe(false);
    expect(v.lockPath).toBeUndefined();
  });

  test("an optional member without a value is left out when encoding", () => {
    expect(encode(Occurrence, { manifestPath: "a", currentVersion: "1", lockPath: undefined })).toEqual({
      manifestPath: "a",
      currentVersion: "1",
    });
  });

  test("an optional null member decodes as missing & encodes as left out", () => {
    const R = record("R", [field("registry", nullable(string), false)]);
    expect(decode(R, { registry: null })).toEqual({});
    expect(encode(R, { registry: null })).toEqual({});
  });

  test("a required nullable member encodes as null", () => {
    expect(encode(Dependency, { name: "a", registry: null, occurrences: [] })).toEqual({
      name: "a",
      registry: null,
      occurrences: [],
    });
  });

  test("a missing required member fails, naming it", () => {
    const err = failure(() => encode(Dependency, { name: "a", registry: null }));
    expect(err.path).toBe("$.occurrences");
    expect(err.message).toContain("required member occurrences is missing");
  });

  test("members named like Object.prototype's are read from the value only", () => {
    const R = record("R", [field("toString", string, false), field("constructor", string, false)]);
    expect(decode(R, {})).toEqual({});
    expect(encode(R, {})).toEqual({});
    expect(decode(R, { toString: "a" })).toEqual({ toString: "a" });
  });

  test("unknown members are dropped", () => {
    expect(decode(record("R", [field("a", string, true)]), { a: "x", b: 1 })).toEqual({ a: "x" });
  });

  test("references are resolved when checked, so types can be recursive", () => {
    const Node: TypeDesc = record("Node", [field("children", list(ref(() => Node)), true)]);
    expect(decode(Node, { children: [{ children: [] }] })).toEqual({ children: [{ children: [] }] });
  });
});

describe("tagged unions", () => {
  test("encoding a variant writes its tag", () => {
    expect(encode(OIDCCredential, { provider: "azure", tenantId: "t" })).toEqual({ provider: "azure", tenantId: "t" });
  });

  test("decoding chooses the variant by its tag", () => {
    expect(decode(OIDCCredential, { provider: "aws", roleArn: "r", other: 1 })).toEqual({
      provider: "aws",
      roleArn: "r",
    });
  });

  test("an unknown tag fails, naming the tag & its value", () => {
    const err = failure(() => decode(OIDCCredential, { provider: "okta" }));
    expect(err.path).toBe("$.provider");
    expect(err.message).toContain('"okta" is no variant of OIDCCredential');
  });

  test("a variant whose tag value is __proto__ is a variant like any other", () => {
    const Proto: TypeDesc = record("UProto", [field("n", integer, true)]);
    const U = union("U", "kind", { ["__proto__"]: Proto, other: record("UOther", []) });
    expect(decode(U, JSON.parse('{"kind": "__proto__", "n": 1}'))).toEqual(JSON.parse('{"kind": "__proto__", "n": 1}'));
  });

  test("a missing tag fails", () => {
    expect(failure(() => decode(OIDCCredential, { tenantId: "t" })).message).toContain("missing");
  });

  test("a variant on its own always encodes its implied tag", () => {
    expect(encode(Azure, { tenantId: "t" })).toEqual({ provider: "azure", tenantId: "t" });
  });

  test("a variant with another tag fails to decode", () => {
    expect(failure(() => decode(Azure, { provider: "aws", tenantId: "t" })).path).toBe("$.provider");
  });
});
