# The doup GitHub platform plugin, built by `task build:doup_platform_github:image` with projects/doup_platform_github/bin
# as the context. It has nothing but the static binary, which embeds Mozilla's CA roots
# (golang.org/x/crypto/x509roots/fallback) for when the proxy is off, as there are none here.
FROM scratch
ARG TARGETARCH
COPY --chmod=0755 doup_platform_github-linux-${TARGETARCH} /doup_platform_github
USER 65534:65534
ENTRYPOINT ["/doup_platform_github"]
