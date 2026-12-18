import { describe, expect, test } from "bun:test";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { archiveEntries, archiveName, binaries, builtPath, checksums, platforms } from "./package";
import { releaseAssetNames } from "./release-artifacts";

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

describe("checksums", () => {
  test("is sha256sum formatted & sorted by archive name", async () => {
    const dir = await mkdtemp(path.join(tmpdir(), "doup-checksums-"));
    try {
      await writeFile(path.join(dir, "b.tar.gz"), "b");
      await writeFile(path.join(dir, "a.zip"), "a");
      expect(await checksums([path.join(dir, "b.tar.gz"), path.join(dir, "a.zip")])).toBe(
        "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb  a.zip\n" +
          "3e23e8160039594a33894f6564e1b1348bbd7a0088d42c4acb73eeaed59c009d  b.tar.gz\n",
      );
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  });
});

describe("releaseAssetNames", () => {
  test("are the twelve archives, the checksums & the install scripts", () => {
    expect(releaseAssetNames()).toHaveLength(15);
    expect(releaseAssetNames().slice(-3)).toEqual(["checksums.txt", "install.sh", "install.ps1"]);
  });
});
