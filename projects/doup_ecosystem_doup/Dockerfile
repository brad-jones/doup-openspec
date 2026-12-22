# The doup ecosystem plugin, built by `task build:doup_ecosystem_doup:image` with projects/doup_ecosystem_doup/bin as the
# context. It has nothing but the static binary, which embeds Mozilla's CA roots (golang.org/x/crypto/x509roots/fallback)
# for when the proxy is off, as there are none here. NOTES_GITHUB is the notes plugin it declares: an image pinned by
# digest, or a local image ID, which the build tasks & the release always pass. It has no default.
FROM scratch
ARG TARGETARCH
ARG NOTES_GITHUB
COPY --chmod=0755 doup_ecosystem_doup-linux-${TARGETARCH} /doup_ecosystem_doup
LABEL dev.doup.notes.github="${NOTES_GITHUB:?}"
USER 65534:65534
ENTRYPOINT ["/doup_ecosystem_doup"]
