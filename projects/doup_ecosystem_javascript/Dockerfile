FROM scratch
ARG TARGETARCH
COPY --chmod=0755 doup_ecosystem_javascript-linux-${TARGETARCH} /doup_ecosystem_javascript
USER 65534:65534
ENTRYPOINT ["/doup_ecosystem_javascript"]
