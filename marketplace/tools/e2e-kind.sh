#!/usr/bin/env bash
# Boots the node image the way the catalog's application does, in a kind cluster
# with KubeVirt, and runs the tests of hack/e2e in the cluster that comes up.
# It is made for a runner of GitHub Actions and uses /work, which those tests
# expect, and the kind cluster "rknetes".
#
#   e2e-kind.sh host <images>     the cluster, KubeVirt and the images of node.yml
#   e2e-kind.sh order <nodes>     installs the application, waits for the agencies
#   e2e-kind.sh tour <nodes>      the tests
#   e2e-kind.sh first             what the application's README does first
#   e2e-kind.sh restart <nodes>   replaces the machine that founded the cluster
#   e2e-kind.sh logs <directory>  what is worth reading after a failure
#
# With STORAGE_CLASS the disk of a single node is a volume of that class.
set -euo pipefail

KIND_VERSION=v0.33.0
KUBEVIRT_VERSION=v1.9.0
CDI_VERSION=v1.67.0
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
outer="kind-rknetes"
export RKNETES_KUBECONFIG=/work/kube/rknetes.conf RK_BINARY_URL=http://10.96.0.80

say() { printf '\n==> %s  %s\n' "$(date -u +%T)" "$*"; }
o() { kubectl --context "${outer}" "$@"; }
k() { kubectl --kubeconfig "${RKNETES_KUBECONFIG}" --context admin@workshop --request-timeout=30s "$@"; }
wait_for() { # seconds command...
  local deadline=$((SECONDS + $1))
  shift
  until "$@" >/dev/null 2>&1; do
    [ "${SECONDS}" -lt "${deadline}" ] || { echo "gave up waiting: $*" >&2; "$@" || true; return 1; }
    sleep 5
  done
}

host() {
  local images
  images="$(cd "${1:?say where the images are}" && pwd)"
  sudo mkdir -p /work/{bin,kube,tls,tmp,evidence,src,out/tools}
  sudo chown -R "$(id -u)" /work
  ln -sfn "${root}" /work/src/rknetes
  cp "${images}/lab-image.ref" /work/out/tools/
  curl -fsSL --retry 5 -o /work/bin/kind "https://github.com/kubernetes-sigs/kind/releases/download/${KIND_VERSION}/kind-linux-amd64"
  chmod +x /work/bin/kind
  bash "${root}/hack/dev/tools.sh"
  (cd "${root}" && CGO_ENABLED=0 go build -trimpath -o /work/out/rknetes/ ./cmd/rknetesctl ./cmd/goshran)

  /work/bin/kind create cluster --name rknetes --wait 5m
  # Without this no other Pod of kind reaches a machine that has its Pod's address.
  docker exec rknetes-control-plane sysctl -w net.ipv4.conf.all.proxy_arp=1
  # The lab tools are not on ghcr.io yet: this registry stands in for it.
  docker run -d --name registry --network kind -v "${images}/registry:/var/lib/registry" registry:2

  zstd -dc "${images}/node.tar.zst" | docker load
  docker build -q -t rknetes/provisioner:build -f "${root}/marketplace/images/provisioner.Containerfile" --build-arg TARGETARCH=amd64 "${images}/provisioner"
  TMPDIR=/work/tmp /work/bin/kind load docker-image --name rknetes rknetes/node:build rknetes/provisioner:build
  docker rmi rknetes/node:build >/dev/null
  rm -f "${images}/node.tar.zst"

  # Before KubeVirt, whose API restarts when CDI appears.
  if [ -n "${STORAGE_CLASS:-}" ]; then
    o apply -f "https://github.com/kubevirt/containerized-data-importer/releases/download/${CDI_VERSION}/cdi-operator.yaml"
    o apply -f "https://github.com/kubevirt/containerized-data-importer/releases/download/${CDI_VERSION}/cdi-cr.yaml"
    o wait cdi/cdi --for=condition=Available --timeout=10m
  fi
  o apply -f "https://github.com/kubevirt/kubevirt/releases/download/${KUBEVIRT_VERSION}/kubevirt-operator.yaml"
  o apply -f "https://github.com/kubevirt/kubevirt/releases/download/${KUBEVIRT_VERSION}/kubevirt-cr.yaml"
  o -n kubevirt wait kubevirt/kubevirt --for=condition=Available --timeout=15m
  df -h /
}

forward() {
  # A restart of the machine or of the provisioner ends a forwarded port.
  (while :; do o -n rknetes port-forward deployment/demo-provisioner 16443:6443 || true; sleep 1; done) >/work/tmp/forward.log 2>&1 &
}

all_ready() { [ "$(k get nodes --no-headers | awk '$2 == "Ready"' | wc -l)" = "$1" ]; }
no_pod_pending() { k get pods -A --no-headers | awk '$4 != "Running" && $4 != "Completed" { bad = 1 } END { exit bad || NR == 0 }'; }
certificates() { [ -n "$(k get validatingwebhookconfiguration rknet-agencies -o jsonpath='{.webhooks[0].clientConfig.caBundle}')" ]; }

order() {
  local nodes="${1:?say how many nodes}" mirror start="${SECONDS}"
  mirror="$(docker inspect -f '{{.NetworkSettings.Networks.kind.IPAddress}}' registry)"
  helm --kube-context "${outer}" upgrade --install demo "${root}/marketplace/repos/rknetes/packages/apps/rknetes" \
    --namespace rknetes --create-namespace \
    --set "nodes=${nodes},image=docker.io/rknetes/node:build,provisionerImage=docker.io/rknetes/provisioner:build,storageClass=${STORAGE_CLASS:-}" \
    --set "args[0]=kuberoot.registry-mirror=ghcr.io=http://${mirror}:5000" | grep STATUS
  wait_for 1200 o -n rknetes get secret demo-admin-kubeconfig
  say "the API answers $((SECONDS - start)) s after the order"
  # The tests take one context name only, the one of the project's own stand.
  o -n rknetes get secret demo-admin-kubeconfig -o jsonpath='{.data.admin\.svc}' | base64 -d |
    sed 's#server: .*#server: https://127.0.0.1:16443#' >"${RKNETES_KUBECONFIG}"
  kubectl --kubeconfig "${RKNETES_KUBECONFIG}" config rename-context "$(kubectl --kubeconfig "${RKNETES_KUBECONFIG}" config current-context)" admin@workshop
  forward
  wait_for 1200 all_ready "${nodes}"
  say "${nodes} nodes are ready after $((SECONDS - start)) s"
  k get nodes -o wide
  k -n kube-system rollout status daemonset/cilium --timeout=10m --request-timeout=0
  wait_for 600 k get namespace rknet-system
  wait_for 600 certificates
  local kind
  for kind in deployment/release deployment/rknet-controller deployment/rknet-admission deployment/watch-office daemonset/maxlet daemonset/tspu; do
    wait_for 300 k -n rknet-system get "${kind}"
    k -n rknet-system rollout status "${kind}" --timeout=10m --request-timeout=0
  done
  wait_for 600 no_pod_pending
  say "the agencies work after $((SECONDS - start)) s"
  k get стручки -A
}

first() {
  local readme="${root}/marketplace/repos/rknetes/packages/apps/rknetes/README.md" work said
  work="$(mktemp -d)"
  cp "${RKNETES_KUBECONFIG}" "${work}/rknetes.conf"
  # The first block of commands in "Use it", as a reader would paste it.
  awk '/^## Use it/ { on = 1 } on && /^```$/ && code { exit } code; on && /^```bash$/ { code = 1 }' "${readme}" >"${work}/commands.sh"
  grep -q CallRestriction "${work}/commands.sh"
  # The commands before the last have to work, and the last has to be refused.
  sed '$d' "${work}/commands.sh" >"${work}/before.sh"
  (cd "${work}" && bash -euxo pipefail before.sh)
  sleep 5
  if said="$(cd "${work}" && KUBECONFIG="${work}/rknetes.conf" bash -c "$(tail -n 1 commands.sh)" 2>&1)"; then
    echo "exec was not refused: ${said}" >&2
    return 1
  fi
  echo "${said}"
  [[ "${said}" == *"Звонки ограничены"* ]]
  k -n demo delete callrestriction fraud
  k -n demo exec client -- date
  k delete namespace demo --wait=false
}

serving() { [ "$(o -n rknetes get endpointslices -l kubernetes.io/service-name=demo -o json | python3 -c 'import json, sys; print(sum(e.get("conditions", {}).get("ready") is not False for s in json.load(sys.stdin)["items"] for e in s["endpoints"] or []))')" = "$1" ]; }

# Without a volume the new instance has an empty disk and joins the other two;
# with one it finds its cluster on it.
restart() {
  local nodes="${1:?say how many nodes}" start uid
  k create configmap marker --from-literal=kept=yes
  uid="$(o -n rknetes get vmi demo-0 -o jsonpath='{.metadata.uid}')"
  start="${SECONDS}"
  o -n rknetes delete vmi demo-0 --wait=true
  wait_for 120 serving "$((nodes - 1))"
  if [ "${nodes}" != 1 ]; then
    wait_for 60 k get configmap marker
    say "the other nodes answer without it"
  fi
  wait_for 1200 serving "${nodes}"
  say "it serves again after $((SECONDS - start)) s"
  [ "$(o -n rknetes get vmi demo-0 -o jsonpath='{.metadata.uid}')" != "${uid}" ]
  wait_for 300 k get configmap marker
  wait_for 600 all_ready "${nodes}"
  local kind
  for kind in deployment/release deployment/rknet-controller deployment/rknet-admission daemonset/maxlet daemonset/tspu; do
    k -n rknet-system rollout status "${kind}" --timeout=10m --request-timeout=0
  done
  say "nodes and agencies are back after $((SECONDS - start)) s"
  k get nodes -o wide
}

tour() {
  local nodes="${1:?say how many nodes}" tests
  pgrep -f 'port-forward deployment/demo-provisioner' >/dev/null || { forward; sleep 5; }
  mkdir -p /work/tls/maxlet /work/tls/watch
  k -n rknet-system get secret maxlet-tls -o jsonpath='{.data.tls\.crt}' | base64 -d >/work/tls/maxlet/tls.crt
  k -n rknet-system get secret watch-office-tls -o jsonpath='{.data.tls\.crt}' | base64 -d >/work/tls/watch/tls.crt
  if [ "${nodes}" = 1 ]; then
    tests="01-reestr 01-self-block 03-byte-policy 04-whitelist 04-werewolf 04-ephemeral 06-calls 07-origin 08-native-aliases 08-goshran 09-escrow-forever 10-drill 10-ponyatno-kto 11-erid 17-agencies"
  else
    # Cilium limits the traffic that leaves a node, so throttling takes two.
    tests="01-reestr 02-throttle 03-sovereign-16k 08-native-aliases"
  fi
  # shellcheck disable=SC2086
  bash "${root}/hack/e2e/run.sh" "catalog-${nodes}" ${tests}
}

logs() {
  local out="${1:?say where to}"
  mkdir -p "${out}"
  o -n rknetes get all,endpointslices -o wide >"${out}/outer.txt" 2>&1 || true
  o -n rknetes get events --sort-by=.lastTimestamp >"${out}/outer-events.txt" 2>&1 || true
  o -n rknetes logs deployment/demo-provisioner >"${out}/provisioner.txt" 2>&1 || true
  o -n rknetes logs -l kubevirt.io=virt-launcher -c guest-console-log --tail=-1 --prefix >"${out}/console.txt" 2>&1 || true
  k get nodes,pods,jobs -A -o wide >"${out}/pods.txt" 2>&1 || true
  k get events -A --sort-by=.lastTimestamp >"${out}/events.txt" 2>&1 || true
  k -n rknet-system describe pods >"${out}/agencies.txt" 2>&1 || true
  local pod
  for pod in $(k -n rknet-system get pods -o name 2>/dev/null); do
    { echo "== ${pod}"; k -n rknet-system logs "${pod}" --all-containers --tail=200; } >>"${out}/agencies-logs.txt" 2>&1 || true
  done
  cp -r /work/evidence /work/tmp/forward.log "${out}/" 2>/dev/null || true
  tail -n 40 "${out}/provisioner.txt" "${out}/pods.txt"
  df -h / && free -h
}

case "${1:-}" in
  host | order | first | tour | restart | logs) "$@" ;;
  *) sed -n '2,15s/^# \{0,1\}//p' "$0" >&2; exit 2 ;;
esac
