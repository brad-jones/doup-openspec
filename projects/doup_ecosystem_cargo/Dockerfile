# The Cargo ecosystem plugin, built by `task build:doup_ecosystem_cargo:image` with projects/doup_ecosystem_cargo/bin as
# the context. It has nothing but the static binary, which embeds Mozilla's CA roots for when the proxy is off. Cargo
# itself runs in a Rust image through the host. NOTES_GITHUB is the notes plugin it declares: an image pinned by digest,
# or a local image ID, which the build tasks & the release always pass. It has no default, so an image that names no
# notes plugin can't be built.
FROM scratch
ARG TARGETARCH
ARG NOTES_GITHUB
COPY --chmod=0755 doup_ecosystem_cargo-linux-${TARGETARCH} /doup_ecosystem_cargo
LABEL dev.doup.notes.github="${NOTES_GITHUB:?}"
USER 65534:65534
ENTRYPOINT ["/doup_ecosystem_cargo"]
