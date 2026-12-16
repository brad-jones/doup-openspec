# The doup proxy, built by `task build:doup_proxy:image` with projects/doup_proxy/bin as the context. It has nothing
# but the static binary, which trusts Mozilla's roots (golang.org/x/crypto/x509roots/fallback) as there are none here.
FROM scratch
ARG TARGETARCH
COPY --chmod=0755 doup_proxy-linux-${TARGETARCH} /doup_proxy
USER 65534:65534
ENTRYPOINT ["/doup_proxy"]
