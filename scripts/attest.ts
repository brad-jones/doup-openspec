import { attestProvenance, createStorageRecord } from "@actions/attest";
import { attachArtifactToImage, getRegistryCredentials } from "@sigstore/oci";
import { digestPattern } from "./release-artifacts";

const provenanceType = "https://slsa.dev/provenance/v1";

// Signs a build provenance attestation for an image, as actions/attest does with push-to-registry: the attestation is
// stored with the repository's attestations & attached to the image in its registry. Only works inside a workflow run
// with `id-token: write` & `attestations: write`, & docker logged in to the registry.
export async function attestImage(o: { name: string; digest: string; token: string }): Promise<void> {
  if (!digestPattern.test(o.digest)) {
    throw new Error(`"${o.digest}" isn't an image digest, eg: sha256:<64 hex digits>.`);
  }
  if (!Bun.env["ACTIONS_ID_TOKEN_REQUEST_URL"]) {
    throw new Error(
      "Attesting needs the workflow's `id-token: write` permission, ACTIONS_ID_TOKEN_REQUEST_URL is unset.",
    );
  }
  const attestation = await attestProvenance({
    subjectName: o.name,
    subjectDigest: { sha256: o.digest.slice("sha256:".length) },
    token: o.token,
  });
  await attachArtifactToImage({
    credentials: getRegistryCredentials(o.name),
    imageName: o.name,
    imageDigest: o.digest,
    artifact: Buffer.from(JSON.stringify(attestation.bundle)),
    mediaType: attestation.bundle.mediaType,
    annotations: {
      "dev.sigstore.bundle.content": "dsse-envelope",
      "dev.sigstore.bundle.predicateType": provenanceType,
    },
    fetchOpts: { timeout: 30000, retry: 3 },
  });
  // As actions/attest does, a failure here, eg: the owner isn't an organization, doesn't fail the release.
  try {
    await createStorageRecord(
      { name: o.name, digest: o.digest },
      { registryUrl: `https://${o.name.split("/")[0]}` },
      o.token,
    );
  } catch (error) {
    console.warn(`couldn't create a storage record for ${o.name}: ${error}`);
  }
  console.log(`attested ${o.name}@${o.digest}`);
}
