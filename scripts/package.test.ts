import { describe, expect, test } from "bun:test";
import { archiveEntries, archiveName, binaries, builtPath, platforms } from "./package";

const [doup, bindgen] = binaries;

describe("archiveName", () => {
  test("windows archives are zips", () => {
    expect(archiveName("doup_bindgen", { os: "windows", arch: "amd64" })).toBe("doup_bindgen-windows-amd64.zip");
  });

  test("other archives are tarballs, with no version in the name", () => {
    expect(archiveName("doup", { os: "linux", arch: "arm64" })).toBe("doup-linux-arm64.tar.gz");
    expect(archiveName("doup", { os: "darwin", arch: "amd64" })).toBe("doup-darwin-amd64.tar.gz");
  });

  test("every release has twelve archives", () => {
    const names = binaries.flatMap((b) => platforms.map((p) => archiveName(b.name, p)));
    expect(new Set(names).size).toBe(12);
  });
});

describe("archiveEntries", () => {
  test("the binary has no platform suffix, & .exe on windows", () => {
    expect(archiveEntries(doup, { os: "windows", arch: "arm64" })).toEqual(["doup.exe", "LICENSE", "README.md"]);
    expect(archiveEntries(bindgen, { os: "darwin", arch: "arm64" })).toEqual(["doup_bindgen", "LICENSE", "README.md"]);
  });
});

describe("builtPath", () => {
  test("is where task build writes the binary", () => {
    expect(builtPath(doup, { os: "windows", arch: "amd64" })).toBe("projects/doup_cli/bin/doup-windows-amd64.exe");
    expect(builtPath(bindgen, { os: "linux", arch: "arm64" })).toBe(
      "projects/doup_bindgen/bin/doup_bindgen-linux-arm64",
    );
  });
});
