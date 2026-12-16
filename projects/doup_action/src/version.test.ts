import { describe, expect, test } from "bun:test";
import { resolveVersion } from "./version.ts";

describe("resolveVersion", () => {
  test("runs the doup of the action's own release", () => {
    expect(resolveVersion("", "0.2.0")).toBe("0.2.0");
  });

  test("prefers the version input, with or without a v prefix", () => {
    expect(resolveVersion("v0.1.1", "0.2.0")).toBe("0.1.1");
    expect(resolveVersion("0.1.1", "0.2.0")).toBe("0.1.1");
  });

  test("needs the version input when the action isn't part of a release", () => {
    expect(() => resolveVersion("", "0.0.0-dev")).toThrow("set the version input");
    expect(resolveVersion("0.1.1", "0.0.0-dev")).toBe("0.1.1");
  });
});
