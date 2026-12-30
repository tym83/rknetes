#!/usr/bin/env bash
# Writes what a node applies to its new cluster by itself: Cilium, the custom
# resource definitions, the agencies and their files. Runs in the builder, after
# the components and the lab tools.
#
#   addons.sh <directory>
#
# These manifests are in a public image, so no key may be in them. The nodes'
# clusters make their own: Cilium with its certgen Job, the agencies with
# rknet-certificates.
set -euo pipefail
cd "$(dirname "$0")/../.."
out="${1:?say where the manifests go}"
mkdir -p "${out}"

helm template cilium cilium --repo https://helm.cilium.io --version "${CILIUM_VERSION:?}" --namespace kube-system \
  --kube-version v1.37.1 --include-crds \
  --set ipam.mode=kubernetes --set kubeProxyReplacement=false \
  --set cni.chainingMode=portmap --set rollOutCiliumPods=true \
  --set bandwidthManager.enabled=true --set 'policyCIDRMatchMode={pods,nodes}' \
  --set operator.replicas=1 --set bpf.masquerade=true \
  --set hubble.enabled=true --set hubble.relay.enabled=true \
  --set hubble.tls.auto.method=cronJob --set hubble.tls.auto.schedule='0 0 1 */4 *' >"${out}/40-cilium.yaml"
cp deploy/crds.yaml "${out}/50-rknetes-crds.yaml"
python3 hack/image/addons.py /work/out/rknetes "$(cat hack/package/runtime-image.ref)" "$(cat /work/out/tools/lab-image.ref)" >"${out}/60-rknetes.yaml"
if grep -lE 'PRIVATE KEY|tls\.key: *[A-Za-z0-9+/"]' "${out}"/*.yaml; then
  echo 'a key is in the manifests of a public image' >&2
  exit 1
fi
ls -l "${out}"
