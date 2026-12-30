#!/usr/bin/env python3
"""The agencies as manifests for the node image.

    addons.py <programs> <runtime image> <lab image>

hack/package/chart.py makes a chart that downloads the programs from the
builder's private address. A cluster of the catalog has no builder: every node
carries the programs in /usr/lib/rknetes/release, one Pod serves them at a fixed
address, and the workloads check their hashes as before.
"""
import hashlib
import json
import os
import pathlib
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
NAMESPACE = "rknet-system"
# In the part of the Service range that Kubernetes leaves to fixed addresses.
ADDRESS = "10.96.0.80"
URL = f"http://{ADDRESS}"
RELEASE = "/usr/lib/rknetes/release"
HELPERS = ("pigeon", "drill-trigger", "archive-agent")


def meta(name: str, **more) -> dict:
    return {"name": name, "namespace": NAMESPACE, **more}


def main() -> None:
    programs, runtime, lab = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3]
    for image in (runtime, lab):
        if "@sha256:" not in image:
            sys.exit(f"{image} is not pinned by a digest")

    def sha(name: str) -> str:
        return hashlib.sha256((programs / name).read_bytes()).hexdigest()

    def rendered(script: str, **env: str) -> list[dict]:
        out = subprocess.check_output([sys.executable, str(ROOT / script)], env={**os.environ, **env})
        return json.loads(out)["items"]

    objects = [
        # Programs of the agencies start only where this says that the cluster is their own.
        {"apiVersion": "v1", "kind": "ConfigMap", "metadata": {"name": "rknetes-stand", "namespace": "kube-system"},
         "data": {"scope": "nested-only", "podCIDR": "10.42.0.0/16", "serviceCIDR": "10.96.0.0/12"}},
        {"apiVersion": "v1", "kind": "Namespace", "metadata": {"name": NAMESPACE, "labels": {"pod-security.kubernetes.io/enforce": "privileged"}}},
        {"apiVersion": "v1", "kind": "Namespace", "metadata": {"name": "sorm"}},
        {"apiVersion": "v1", "kind": "ConfigMap", "metadata": meta("runtime-artifacts", labels={"rknetes.su/managed": "true"}),
         "data": {"url": URL, "image": lab, **{f"sha256.{n}": sha(n) for n in HELPERS}}},
        {"apiVersion": "v1", "kind": "Service", "metadata": meta("release"),
         "spec": {"clusterIP": ADDRESS, "selector": {"app": "release"}, "ports": [{"port": 80, "targetPort": 8080}]}},
        {"apiVersion": "apps/v1", "kind": "Deployment", "metadata": meta("release"),
         "spec": {"replicas": 1, "selector": {"matchLabels": {"app": "release"}}, "template": {
             "metadata": {"labels": {"app": "release"}},
             "spec": {"automountServiceAccountToken": False, "containers": [{
                 "name": "files", "image": runtime, "command": ["httpd", "-f", "-p", "8080", "-h", "/release"],
                 "readinessProbe": {"tcpSocket": {"port": 8080}, "periodSeconds": 2},
                 "securityContext": {"runAsNonRoot": True, "runAsUser": 65534, "allowPrivilegeEscalation": False, "readOnlyRootFilesystem": True, "capabilities": {"drop": ["ALL"]}},
                 "resources": {"requests": {"cpu": "10m", "memory": "16Mi"}, "limits": {"cpu": "1", "memory": "128Mi"}},
                 "volumeMounts": [{"name": "release", "mountPath": "/release", "readOnly": True}]}],
                 "volumes": [{"name": "release", "hostPath": {"path": RELEASE, "type": "Directory"}}]}}}},
    ]

    def download(name: str, directory: str) -> list[str]:
        # The address answers as soon as the Pod above does: wait for it here, not in restarts.
        return ["sh", "-ec", f'until wget -q -O {directory}/{name} "$1/{name}"; do sleep 2; done; '
                f'echo "$2  {directory}/{name}" | sha256sum -c -; chmod 755 {directory}/{name}', "download", URL, sha(name)]

    # The webhooks' certificates are made in the cluster, after these objects.
    agencies = rendered("hack/stand/render.py", RK_BINARY_URL=URL, RK_CA="")
    for o in agencies:
        for hook in o.get("webhooks", []):
            del hook["clientConfig"]["caBundle"]
        if o["kind"] in ("Deployment", "DaemonSet"):
            pod, name = o["spec"]["template"]["spec"], o["metadata"]["name"]
            for c in pod["initContainers"] + pod["containers"]:
                c["image"] = runtime
            pod["initContainers"][0]["command"] = download(name, "/out" if o["kind"] == "Deployment" else "/bin/rk")
    objects += agencies
    objects += rendered("hack/tspu/render.py", TSPU_URL=URL, TSPU_SHA=sha("tspu"), TSPU_OBJECT_SHA=sha("tspu.o"), TSPU_IMAGE=runtime)

    account = "rknet-certificates"
    objects += [
        {"apiVersion": "v1", "kind": "ServiceAccount", "metadata": meta(account)},
        {"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "Role", "metadata": meta(account), "rules": [
            {"apiGroups": [""], "resources": ["secrets"], "verbs": ["create"]},
            {"apiGroups": [""], "resources": ["secrets"], "resourceNames": ["admission-tls", "maxlet-tls", "watch-office-tls"], "verbs": ["get"]}]},
        {"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "RoleBinding", "metadata": meta(account),
         "roleRef": {"apiGroup": "rbac.authorization.k8s.io", "kind": "Role", "name": account},
         "subjects": [{"kind": "ServiceAccount", "name": account, "namespace": NAMESPACE}]},
        # Like every program of the agencies, it first reads the mark of the cluster.
        {"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "Role", "metadata": {"name": account, "namespace": "kube-system"}, "rules": [
            {"apiGroups": [""], "resources": ["configmaps"], "resourceNames": ["rknetes-stand"], "verbs": ["get"]}]},
        {"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "RoleBinding", "metadata": {"name": account, "namespace": "kube-system"},
         "roleRef": {"apiGroup": "rbac.authorization.k8s.io", "kind": "Role", "name": account},
         "subjects": [{"kind": "ServiceAccount", "name": account, "namespace": NAMESPACE}]},
        {"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "ClusterRole", "metadata": {"name": account}, "rules": [
            {"apiGroups": ["admissionregistration.k8s.io"], "resources": ["validatingwebhookconfigurations"], "resourceNames": ["rknet-agencies"], "verbs": ["get", "update"]},
            {"apiGroups": ["admissionregistration.k8s.io"], "resources": ["mutatingwebhookconfigurations"], "resourceNames": ["rknet-origin"], "verbs": ["get", "update"]}]},
        {"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "ClusterRoleBinding", "metadata": {"name": account},
         "roleRef": {"apiGroup": "rbac.authorization.k8s.io", "kind": "ClusterRole", "name": account},
         "subjects": [{"kind": "ServiceAccount", "name": account, "namespace": NAMESPACE}]},
        {"apiVersion": "batch/v1", "kind": "Job", "metadata": meta(account), "spec": {"backoffLimit": 20, "template": {"spec": {
            "serviceAccountName": account, "restartPolicy": "OnFailure",
            "initContainers": [{"name": "binary", "image": runtime, "command": download(account, "/rk"), "volumeMounts": [{"name": "bin", "mountPath": "/rk"}]}],
            "containers": [{"name": "certificates", "image": runtime, "command": ["/rk/" + account],
                            "resources": {"requests": {"cpu": "10m", "memory": "32Mi"}, "limits": {"cpu": "1", "memory": "128Mi"}},
                            "volumeMounts": [{"name": "bin", "mountPath": "/rk", "readOnly": True}]}],
            "volumes": [{"name": "bin", "emptyDir": {}}]}}}},
    ]
    print("\n---\n".join(json.dumps(o, ensure_ascii=False) for o in objects))


if __name__ == "__main__":
    main()
