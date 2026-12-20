# The doup GitHub notes plugin, built by `task build:doup_notes_github:image` with projects/doup_notes_github/bin as the
# context. It has nothing but the static binary, which embeds Mozilla's CA roots (golang.org/x/crypto/x509roots/fallback)
# for when the proxy is off, as there are none here.
FROM scratch
ARG TARGETARCH
COPY --chmod=0755 doup_notes_github-linux-${TARGETARCH} /doup_notes_github
USER 65534:65534
ENTRYPOINT ["/doup_notes_github"]
