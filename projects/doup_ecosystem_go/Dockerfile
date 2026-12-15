FROM scratch
ARG TARGETARCH
COPY doup_ecosystem_go-linux-${TARGETARCH} /doup_ecosystem_go
USER 65534:65534
ENTRYPOINT ["/doup_ecosystem_go"]
