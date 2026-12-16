FROM scratch
ARG TARGETARCH
COPY --chmod=0755 doup_ecosystem_go-linux-${TARGETARCH} /doup_ecosystem_go
USER 65534:65534
ENTRYPOINT ["/doup_ecosystem_go"]
