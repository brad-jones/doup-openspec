#!/usr/bin/env bun
import { Crust } from "@crustjs/core";
import { help, schema } from "@crustjs/extensions";
import Ajv2020, { type ErrorObject, type ValidateFunction } from "ajv/dist/2020";
import { Glob } from "bun";
import { extname, join } from "node:path";
import { isMap, isScalar, isSeq, parseDocument } from "yaml";

const projectDir = join(import.meta.dir, "..");

// A reason a document is invalid, at the JSON pointer of the value it concerns. `keyword` is the failing JSON Schema
// keyword, for problems found by the meta-schema.
interface Problem {
  pointer: string;
  message: string;
  keyword?: string;
}

const escapePointer = (token: string) => token.replaceAll("~", "~0").replaceAll("/", "~1");

const formatProblems = (problems: Problem[]) =>
  problems.map((p) => `${JSON.stringify(p.pointer)} ${p.message}`).join("; ");

// Ajv reports missing, unexpected & badly named properties at their parent object, so point at the property itself.
function locate(error: ErrorObject): string {
  const params = error.params as Record<string, unknown>;
  const child = params.missingProperty ?? params.additionalProperty ?? params.propertyName;
  return typeof child === "string" ? `${error.instancePath}/${escapePointer(child)}` : error.instancePath;
}

// A document is only valid if it maps onto JSON: unique string keys & JSON values only.
function checkYamlNode(node: unknown, pointer: string, problems: Problem[]) {
  if (isMap(node)) {
    const seen = new Set<string>();
    for (const { key, value } of node.items) {
      if (!isScalar(key) || typeof key.value !== "string") {
        const name = isScalar(key) ? String(key.value) : String(key);
        problems.push({ pointer: `${pointer}/${escapePointer(name)}`, message: "mapping key is not a string" });
        continue;
      }
      const child = `${pointer}/${escapePointer(key.value)}`;
      if (seen.has(key.value)) problems.push({ pointer: child, message: "duplicate key" });
      seen.add(key.value);
      checkYamlNode(value, child, problems);
    }
  } else if (isSeq(node)) {
    node.items.forEach((item, i) => checkYamlNode(item, `${pointer}/${i}`, problems));
  } else if (isScalar(node)) {
    const v = node.value;
    const isJson = v === null || ["string", "boolean"].includes(typeof v) ||
      (typeof v === "number" && Number.isFinite(v));
    if (!isJson) problems.push({ pointer, message: "value is not a JSON value" });
  }
}

// Parses a document's text, as YAML 1.2 or JSON depending on its format.
function parse(text: string, format: "yaml" | "json"): { value?: unknown; problems: Problem[] } {
  let json: unknown;
  if (format === "json") {
    try {
      json = JSON.parse(text);
    } catch (e) {
      return { problems: [{ pointer: "", message: `invalid JSON: ${(e as Error).message}` }] };
    }
  }
  // JSON is YAML 1.2, so JSON is also read as YAML, as JSON.parse silently keeps only the last of duplicate keys.
  // Duplicates are kept here, so checkYamlNode can report each at its own pointer.
  const doc = parseDocument(text, { version: "1.2", uniqueKeys: false });
  const problems = [...doc.errors, ...doc.warnings].map((e) => ({ pointer: "", message: e.message }));
  if (problems.length > 0) return { problems };
  checkYamlNode(doc.contents, "", problems);
  return { value: format === "json" ? json : doc.toJS(), problems };
}

// Every reason a document's text is invalid, from parsing it or from the meta-schema.
function check(validate: ValidateFunction, text: string, format: "yaml" | "json"): Problem[] {
  const { value, problems } = parse(text, format);
  if (problems.length > 0) return problems;
  if (validate(value)) return [];
  return (validate.errors ?? []).map((e) => ({
    pointer: locate(e),
    message: e.message ?? e.keyword,
    keyword: e.keyword,
  }));
}

function formatOf(file: string): "yaml" | "json" | undefined {
  const ext = extname(file);
  if (ext === ".yaml" || ext === ".yml") return "yaml";
  if (ext === ".json") return "json";
}

async function listFiles(dir: string, sub: string): Promise<string[]> {
  try {
    const files = await Array.fromAsync(new Glob("*").scan({ cwd: join(dir, sub), onlyFiles: true }));
    return files.sort().map((f) => join(sub, f));
  } catch (e) {
    if ((e as NodeJS.ErrnoException).code === "ENOENT") return [];
    throw e;
  }
}

// Each complete document embedded in a markdown file: a fenced yaml or json block whose first key is `openrpc`.
function embeddedDocuments(markdown: string): { line: number; format: "yaml" | "json"; text: string }[] {
  const docs = [];
  for (const m of markdown.matchAll(/^```(yaml|json)\n([\s\S]*?)^```$/gm)) {
    const format = m[1] as "yaml" | "json";
    const text = m[2] ?? "";
    const firstKey = format === "json"
      ? /^\s*\{\s*"openrpc"\s*:/.test(text)
      : text.split("\n").find((l) => l.trim() !== "" && !l.trimStart().startsWith("#"))?.startsWith("openrpc:");
    if (!firstKey) continue;
    const line = markdown.slice(0, m.index).split("\n").length + 1;
    docs.push({ line, format, text });
  }
  return docs;
}

// Checks the meta-schema compiles, & behaves as expected on every example, fixture & embedded document.
export async function checkDoupOpenrpc(dir: string = projectDir): Promise<void> {
  const failures: string[] = [];
  const report = (name: string, failure?: string) => {
    console.log(`${failure ? "✗" : "✓"} ${name}${failure ? `: ${failure}` : ""}`);
    if (failure) failures.push(`${name}: ${failure}`);
  };

  // 1. Compile the meta-schema, so an error in the schema itself fails the check.
  const ajv = new Ajv2020({ strict: true, allErrors: true, validateFormats: false });
  const validate = ajv.compile(await Bun.file(join(dir, "spec.schema.json")).json());
  report("spec.schema.json");

  // 2. Examples & valid fixtures must pass.
  const mustPass = async (sub: string) => {
    for (const file of await listFiles(dir, sub)) {
      const format = formatOf(file);
      if (!format) {
        report(file, "not a .yaml, .yml or .json file");
        continue;
      }
      const problems = check(validate, await Bun.file(join(dir, file)).text(), format);
      report(file, problems.length > 0 ? formatProblems(problems) : undefined);
    }
  };
  await mustPass("examples");
  await mustPass("testdata/valid");

  // 3. Invalid fixtures must fail, at or under the JSON pointer declared by their first line, & with the JSON Schema
  //    keyword declared by their second line, if any. An empty pointer matches every problem, so it needs a keyword.
  for (const file of await listFiles(dir, "testdata/invalid")) {
    if (formatOf(file) !== "yaml") {
      report(file, "invalid fixtures must be YAML, to carry an `# expect: <pointer>` comment");
      continue;
    }
    const text = await Bun.file(join(dir, file)).text();
    const [firstLine = "", secondLine = ""] = text.split("\n");
    const expected = /^# expect: ?(.*)$/.exec(firstLine)?.[1]?.trim();
    if (expected === undefined || (expected !== "" && !expected.startsWith("/"))) {
      report(file, "first line must be `# expect: <JSON pointer>`");
      continue;
    }
    const keyword = /^# keyword: ?(.*)$/.exec(secondLine)?.[1]?.trim() || undefined;
    if (expected === "" && keyword === undefined) {
      report(
        file,
        "an empty `# expect:` pointer matches every problem, so the second line must be `# keyword: <keyword>`",
      );
      continue;
    }
    const problems = check(validate, text, "yaml");
    const matches = (p: Problem) =>
      (p.pointer === expected || p.pointer.startsWith(`${expected}/`)) &&
      (keyword === undefined || p.keyword === keyword);
    const where = `${JSON.stringify(expected)}${keyword ? ` with keyword ${JSON.stringify(keyword)}` : ""}`;
    if (problems.length === 0) {
      report(file, "passed, but was expected to fail");
    } else if (!problems.some(matches)) {
      report(file, `failed, but not at ${where}: ${formatProblems(problems)}`);
    } else {
      report(file);
    }
  }

  // 4. Unchecked fixtures break a rule the meta-schema doesn't check, so they must pass.
  await mustPass("testdata/unchecked");

  // 5. Complete documents embedded in the docs must pass, so the docs can't drift from the meta-schema.
  //    (SPEC.md & README.md count as code in scripts/pr-scope.ts, so a PR changing them is tested. Add any other
  //    Markdown read here to its exception list.)
  for (const md of ["SPEC.md", "README.md"]) {
    const file = Bun.file(join(dir, md));
    if (!(await file.exists())) continue;
    for (const { line, format, text } of embeddedDocuments(await file.text())) {
      const problems = check(validate, text, format);
      report(`${md}:${line}`, problems.length > 0 ? formatProblems(problems) : undefined);
    }
  }

  if (failures.length > 0) {
    throw new Error(`${failures.length} check(s) failed:\n${failures.map((f) => `  - ${f}`).join("\n")}`);
  }
}

// The CLI only runs when this file is executed directly, not when it is imported.
if (import.meta.main) {
  await new Crust(import.meta.file, {
    description: "Checks the extended OpenRPC meta-schema against its examples, test fixtures & embedded documents.",
  })
    .extend(help(), schema())
    .action(async () => {
      await checkDoupOpenrpc();
    })
    .execute();
}
