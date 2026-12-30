# The context holds a static kuberoot-provisioner for each architecture.
# The mode is set here, because an artifact of GitHub Actions loses it.
FROM scratch
ARG TARGETARCH
COPY --chmod=0755 kuberoot-provisioner-${TARGETARCH} /kuberoot-provisioner
USER 65532:65532
ENTRYPOINT ["/kuberoot-provisioner"]
