import { describe, expect, test } from "bun:test";
import { formatArtifacts, formatMarker, parseMarker, releaseNotes, stripReleaseMetadata } from "./release-prepare";

const artifacts = [{ id: 11, name: "archives" }, { id: 22, name: "images" }];

describe("marker", () => {
  test("round trips", () => {
    expect(parseMarker(`notes\n\n${formatMarker("123", "0.2.0")}\n`)).toEqual({ runId: "123", version: "0.2.0" });
  });

  test("is missing from a body without one", () => {
    expect(parseMarker("just notes")).toBeUndefined();
  });
});

describe("stripReleaseMetadata", () => {
  test("leaves only the notes, edits included", () => {
    const body = `### Features\n\n* edited by hand\n\n${formatArtifacts("o/r", "123", "0.2.0", artifacts)}\n\n${
      formatMarker("123", "0.2.0")
    }\n`;
    expect(stripReleaseMetadata(body)).toBe("### Features\n\n* edited by hand\n");
  });
});

describe("formatArtifacts", () => {
  const table = formatArtifacts("o/r", "123", "0.2.0", artifacts);

  test("lists every archive & image tag, linked to the artifact that holds it", () => {
    expect(table).toContain(
      "| `doup-windows-arm64.zip` | GitHub release | [archives](https://github.com/o/r/actions/runs/123/artifacts/11) |",
    );
    expect(table).toContain(
      "| `ghcr.io/brad-jones/doup-openspec/proxy:0.2.0` | ghcr.io | [images](https://github.com/o/r/actions/runs/123/artifacts/22) |",
    );
    expect(table).toContain("`ghcr.io/brad-jones/doup-openspec/ecosystem-go:latest`");
    expect(table).not.toContain("proxy:latest");
    expect(table.match(/GitHub release/g)).toHaveLength(12);
  });

  test("fails when the run lacks an artifact", () => {
    expect(() => formatArtifacts("o/r", "123", "0.2.0", [artifacts[0]!])).toThrow("no images artifact");
  });
});

describe("releaseNotes", () => {
  test("drops the changelog title & version heading", () => {
    const changelog = "# Changelog\n\n## v0.2.0 (2026-12-16)\n\n### Features\n\n* a thing\n\n### Fixes\n\n* a fix\n";
    expect(releaseNotes(changelog)).toBe("### Features\n\n* a thing\n\n### Fixes\n\n* a fix");
  });

  test("drops a patch version's deeper heading too", () => {
    const changelog =
      "# Changelog\n\nKeep a Changelog.\n\n### [v0.1.1](https://x/compare/v0.1.0...abc) (2026-12-16)\n\n" +
      "#### Fixed\n\n* a fix\n";
    expect(releaseNotes(changelog)).toBe("#### Fixed\n\n* a fix");
  });
});
