# The doup ecosystem plugin, built by `task build:doup_ecosystem_doup:image` with projects/doup_ecosystem_doup/bin as the
# context. It has nothing but the static binary, which embeds Mozilla's CA roots (golang.org/x/crypto/x509roots/fallback)
# for when the proxy is off, as there are none here. The release adds the label `dev.doup.notes.github`, which pins the
# notes plugin it depends on by digest.
FROM scratch
ARG TARGETARCH
COPY --chmod=0755 doup_ecosystem_doup-linux-${TARGETARCH} /doup_ecosystem_doup
USER 65534:65534
ENTRYPOINT ["/doup_ecosystem_doup"]
