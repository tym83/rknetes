#!/usr/bin/env bash
# Builds the node image of RKNetes on a machine with Docker, such as a runner of
# GitHub Actions. It runs the same scripts as hack/workshop/up.sh, in the same
# images as the builder pod, and needs no cluster.
#
#   build.sh kuberoot <work>            the pinned kuberoot in <work>/kuberoot
#   build.sh components <work>          Go programs, eo-server, kine, renamed tools
#   build.sh lab-tools <work> <tag>     the image of the lab tools, pushed to <tag>
#   build.sh node <work> <version>      root filesystem and boot files in <work>/out/amd64
#   build.sh disk <work> <image>        a containerDisk with the boot media
#   build.sh provisioner <work> <dir>   kuberoot-provisioner for amd64 and arm64
#
# <work> needs 40 GB. The lab tools come before the node: the node pins them by
# their digest. INSECURE=yes pushes them to a registry without TLS.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# shellcheck source=hack/image/versions.env
source "${root}/hack/image/versions.env"
step="${1:-}"
mkdir -p "${2:?say where to work}"
work="$(cd "$2" && pwd)"
builder=golang:1.26-bookworm

in_builder() {
  local docker="${DOCKER_CONFIG:-${HOME}/.docker}"
  mkdir -p "${docker}"
  docker run --rm --network host -v "${work}:/work" -w /work/src/rknetes \
    -e TMPDIR=/work/tmp -e GOPATH=/work/go -e GOCACHE=/work/gocache -e GOFLAGS=-mod=mod \
    -e GOTOOLCHAIN=auto \
    -e PATH=/work/bin:/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    -e DOCKER_CONFIG=/docker -v "${docker}:/docker:ro" \
    "$@"
}

kuberoot() {
  mkdir -p "${work}/kuberoot"
  if [ ! -d "${work}/kuberoot/.git" ]; then
    git -C "${work}/kuberoot" init -q
    git -C "${work}/kuberoot" fetch -q --depth 1 "${KUBEROOT_REPOSITORY}" "${KUBEROOT_COMMIT}"
    git -C "${work}/kuberoot" checkout -q FETCH_HEAD
  fi
  [ "$(git -C "${work}/kuberoot" rev-parse HEAD)" = "${KUBEROOT_COMMIT}" ]
}

components() {
  mkdir -p "${work}/src/rknetes" "${work}/tmp" "${work}/bin"
  # Sources only, as hack/dev/sync.sh ships them to the builder pod.
  (cd "${root}" && git ls-files -co --exclude-standard -z | tar --null -T - -cf -) | tar -xf - -C "${work}/src/rknetes"
  [ -d "${work}/src/kubernetes-rknetes" ] ||
    git clone -q --depth 1 --branch "${KUBERNETES_VERSION}" https://github.com/kubernetes/kubernetes "${work}/src/kubernetes-rknetes"
  [ "$(git -C "${work}/src/kubernetes-rknetes" rev-parse HEAD)" = "${KUBERNETES_COMMIT}" ]
  in_builder "${builder}" bash -euc '
    git config --global --add safe.directory "*"
    command -v python3 >/dev/null || { apt-get -qq update && apt-get -qq install -y python3 >/dev/null; }
    mkdir -p /work/out/rknetes
    CGO_ENABLED=0 GOFLAGS=-mod=readonly go build -buildvcs=false -trimpath -o /work/out/rknetes/ ./cmd/...
    bash hack/dev/tools.sh
    bash hack/dev/bpf.sh
    bash hack/importozameshchenie.sh /work/src/kubernetes-rknetes
    bash hack/package/kine-source.sh
    bash hack/import/tools.sh
    bash hack/import/compiler.sh'
}

lab_tools() {
  local tag="${1:?say which tag to push}"
  kuberoot
  in_builder -e RK_LAB_IMAGE_TAG="${tag}" -e RK_LAB_IMAGE_NAME="${LAB_IMAGE}" -e INSECURE="${INSECURE:-}" "${builder}" bash -euc '
    # The lab image carries the container runtime and etcd of the node, which
    # at this point is not built: fetch the same releases.
    . /work/kuberoot/build/components.env
    native=/work/lab-native/usr/bin
    mkdir -p "$native"
    curl -fsSL --retry 5 "https://github.com/containerd/containerd/releases/download/v$CONTAINERD_VERSION/containerd-static-$CONTAINERD_VERSION-linux-amd64.tar.gz" | tar -xzf - -C "$native" --strip-components=1 bin/containerd bin/ctr
    curl -fsSL --retry 5 "https://github.com/opencontainers/runc/releases/download/$RUNC_VERSION/runc.amd64" -o "$native/runc"
    curl -fsSL --retry 5 "https://github.com/etcd-io/etcd/releases/download/$ETCD_VERSION/etcd-$ETCD_VERSION-linux-amd64.tar.gz" | tar -xzf - -C "$native" --strip-components=1 "etcd-$ETCD_VERSION-linux-amd64/etcd" "etcd-$ETCD_VERSION-linux-amd64/etcdutl"
    chmod 0755 "$native"/*
    export RK_NATIVE_ROOT=/work/lab-native
    bash hack/research/lab-image.sh'
  cat "${work}/out/tools/lab-image.ref"
}

node() {
  local version="${1:?say which version}" distro="${work}/kuberoot/distros/rknetes"
  kuberoot
  mkdir -p "${distro}/addons"
  cp -R "${work}/kuberoot/distros/edge/." "${distro}/"
  python3 "${root}/distro/kuberoot/rknetes/profile.py" "${work}/kuberoot/distros/edge/profile.yaml" >"${distro}/profile.yaml"
  cat "${root}/distro/kuberoot/rknetes/extras.sh" "${root}/hack/image/extras.sh" >"${distro}/extras.sh"
  # The same Kubernetes under every component, renamed or not.
  sed -i "s/^K8S_VERSION=.*/K8S_VERSION=${KUBERNETES_VERSION}/" "${work}/kuberoot/build/components.env"
  in_builder -e CILIUM_VERSION="${CILIUM_VERSION}" "${builder}" bash -euc '
    command -v python3 >/dev/null || { apt-get -qq update && apt-get -qq install -y python3 >/dev/null; }
    bash hack/image/addons.sh /work/kuberoot/distros/rknetes/addons'
  KUBEROOT_DISTRO=rknetes KUBEROOT_ARCH=amd64 "${work}/kuberoot/hack/e2e/build-image.sh" "${work}/kuberoot" "${work}" "${version#v}"
  ls -l "${work}/out/amd64"
}

disk() {
  local image="${1:?say which image to make}"
  TMPDIR="${work}/tmp" "${work}/kuberoot/marketplace/tools/node-disk.sh" "${work}/out/amd64" amd64 "${image}"
}

provisioner() {
  local out="${1:?say where the programs go}" arch
  kuberoot
  mkdir -p "${out}"
  out="$(cd "${out}" && pwd)"
  for arch in amd64 arm64; do
    (cd "${work}/kuberoot" && CGO_ENABLED=0 GOARCH="${arch}" go build -trimpath -ldflags='-s -w' -o "${out}/kuberoot-provisioner-${arch}" ./cmd/kuberoot-provisioner)
  done
}

shift 2
case "${step}" in
  kuberoot) kuberoot ;;
  components) components ;;
  lab-tools) lab_tools "$@" ;;
  node) node "$@" ;;
  disk) disk "$@" ;;
  provisioner) provisioner "$@" ;;
  *) sed -n '2,17s/^# \{0,1\}//p' "$0" >&2; exit 2 ;;
esac
