/** The platforms doup is released for that the action can run, named as in the release's archive names. */
export type Target = "linux-amd64" | "linux-arm64";

/**
 * Maps the runner's platform & CPU architecture to the doup release archive it runs.
 *
 * Only Linux runners are supported. doup runs its plugins as Linux containers, which GitHub's macOS runners (no
 * Docker) & Windows runners (Windows containers only) can't run.
 */
export function runnerTarget(platform: string = process.platform, arch: string = process.arch): Target {
  if (platform !== "linux") {
    const name = platform === "darwin" ? "macOS" : platform === "win32" ? "Windows" : platform;
    throw new Error(`The doup action only supports Linux runners, not ${name}.`);
  }
  switch (arch) {
    case "x64":
      return "linux-amd64";
    case "arm64":
      return "linux-arm64";
    default:
      throw new Error(`The doup action doesn't support the ${arch} CPU architecture, only x64 & arm64.`);
  }
}
