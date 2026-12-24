// Runs testdata/plugin.ts as a process, as the host does a script plugin, & drives it over its stdin & stdout.

import { describe, expect, test } from "bun:test";
import * as ecosystem from "../gen/ecosystem/bindings.ts";

const traceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01";
const script = new URL("../testdata/plugin.ts", import.meta.url).pathname;

function start(env: Record<string, string> = {}) {
  const proc = Bun.spawn(["bun", "run", script], {
    stdin: "pipe",
    stdout: "pipe",
    stderr: "pipe",
    env: { ...process.env, ...env },
  });
  const stdout: Uint8Array[] = [];
  const input = (async function* () {
    for await (const chunk of proc.stdout) {
      stdout.push(chunk);
      yield chunk;
    }
  })();
  const logs: { level: string; message: string; traceparent: string | undefined }[] = [];
  let exports!: ecosystem.ExportsClient;
  ecosystem.newPeer({
    input,
    write: (d) => {
      proc.stdin.write(d);
      proc.stdin.flush();
    },
  }, (client) => {
    exports = client;
    return {
      hostVersion: () => "0.1.7",
      hostLog: ({ level, message }, ctx) => {
        logs.push({ level, message, traceparent: ctx.meta?.traceparent });
      },
      hostRun: () => ({ stdout: "", stderr: "" }),
    };
  });
  return { proc, exports, logs, stdout };
}

/** Whether bytes are nothing but Content-Length frames. */
function onlyFrames(chunks: Uint8Array[]): boolean {
  let rest = Buffer.concat(chunks).toString("utf8");
  while (rest.length > 0) {
    const m = /^Content-Length: (\d+)\r\n\r\n/.exec(rest);
    if (!m) return false;
    rest = rest.slice(m[0].length + Number(m[1]));
  }
  return true;
}

describe("a script plugin process", () => {
  test("console output is logged through the host, & nothing but frames reach stdout", async () => {
    const { proc, exports, logs, stdout } = start();
    expect(await exports.discoverDeps({ meta: { traceparent } })).toEqual([]);
    await Bun.sleep(50);
    expect(logs).toEqual([{ level: "info", message: "found 2", traceparent }]);

    proc.stdin.end();
    expect(await proc.exited).toBe(0);
    expect(onlyFrames(stdout)).toBe(true);
    const stderr = await new Response(proc.stderr).text();
    expect(stderr).toContain("starting");
    expect(stderr).toContain("x");
  });

  test("a script without every method exits non-zero, naming the missing one", async () => {
    const { proc } = start({ DOUP_TEST_MISSING: "1" });
    expect(await proc.exited).not.toBe(0);
    expect(await new Response(proc.stderr).text()).toContain("applyUpdates");
  });
});
