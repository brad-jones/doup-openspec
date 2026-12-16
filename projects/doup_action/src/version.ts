/** The version a build of the action has baked in when it isn't part of a release, see scripts/build.ts. */
export const devVersion = "0.0.0-dev";

/**
 * The version of doup to run: the `version` input when given, else the version baked into the action at build time,
 * which is the version of the release the action is part of.
 */
export function resolveVersion(input: string, baked: string): string {
  const version = input.trim().replace(/^v/, "");
  if (version !== "") return version;
  if (baked === devVersion) {
    throw new Error(
      `This action isn't part of a doup release (it was built as ${devVersion}), set the version input to the doup version to run.`,
    );
  }
  return baked;
}
