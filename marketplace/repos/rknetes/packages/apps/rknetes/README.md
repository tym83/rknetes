# RKNetes in Cozystack

This application gives you a cluster of the RKNetes distribution. Its nodes are virtual machines that boot the project's own image: the kernel, the init and the installer of kuberoot, the renamed Kubernetes components of RKNetes, and Cilium. When the cluster comes up, the lab agencies start in it without another step.

## What is in the image

| Part | What it is |
|---|---|
| `eo-server`, `hodatay-upstream` | kube-apiserver and kubectl 1.37.1, built from source with the project's patch |
| `gosplan`, `kru`, `uchastkovy`, `pochta` | the scheduler, the controller manager, the kubelet and kube-proxy of the same release, under their domestic names |
| Cilium 1.20.4 | the network, with the bandwidth manager that the throttling uses |
| `rknet-system` | the controller, the admission server, the MAX gateway, the watch office, and the TSPU agent with its eBPF program |
| kubepkg | kuberoot's package manager, which adds CoreDNS, metrics-server and a local storage class |

It is a newer build than native11, the image that the project's [evidence](../../../../../../docs/evidence.md) describes. The Kubernetes sources and the agencies are the same; the kuberoot underneath is newer, because native11 can't read the settings that Cozystack hands to a machine. The conformance result in the evidence belongs to native11.

## Use it

The Secret `rknetes-<name>-admin-kubeconfig` appears when the cluster is ready. Its keys `admin.svc` and `super-admin.svc` are for Pods of the hosting cluster, and `admin.conf` and `super-admin.conf` for access from outside, which needs `external` or `host`. [The installation guide](../../../../../../INSTALL.md#use-the-cluster) shows how to reach the cluster from your computer.

The agencies act only in namespaces with the label `rknetes.su/lab=true`. This makes such a namespace, forbids calls in it, and tries to make one:

```bash
export KUBECONFIG=$PWD/rknetes.conf
kubectl create namespace demo
kubectl label namespace demo rknetes.su/lab=true
kubectl -n demo run client --image=busybox:1.37 --command -- sleep 3600
kubectl -n demo wait --for=condition=Ready pod/client --timeout=2m
kubectl -n demo apply -f - <<'YAML'
apiVersion: rknetes.su/v1alpha1
kind: CallRestriction
metadata: { name: fraud }
spec: { enabled: true }
YAML
kubectl -n demo exec client -- date
```

The last command is refused:

```text
error: unable to upgrade connection: admission webhook "calls.rknetes.su" denied the request: Звонки ограничены для борьбы с мошенниками; подайте обращение через МАКС
```

The message says that calls are restricted to fight fraudsters, and that you may file an appeal through MAX. `kubectl -n demo delete callrestriction fraud` ends the restriction.

The same Pods are listed under their domestic name:

```bash
kubectl get стручки --all-namespaces
```

[The experiments](../../../../../../docs/experiments.md) and [the design](../../../../../../docs/design.md) describe the other agencies. Throttling needs `nodes: 3` to be seen, because Cilium limits the traffic that leaves a node, and with one node none does.

## What happens to the data

Without a `storageClass`, the disk of a node lasts as long as the instance of its virtual machine. A reboot from inside keeps it. A restart from Cozystack, an eviction or the failure of the host gives the machine a new, empty one.

**A single node** then starts with an empty cluster. Set `storageClass` to keep its disk: in our test the node answered about a minute after its instance was replaced, with its cluster.

**Three nodes** go on without the one that lost its disk, as long as only one is affected at a time. kuberoot-provisioner installs it again and lets it join; in our test that took two minutes. Volumes of Pods that were on the lost disk stay lost. Three nodes can't have a `storageClass`, because the members of the cluster's store know each other by address, and a restarted machine gets a new one.

## Settings

| Setting | Default | |
|---|---|---|
| `nodes` | `1` | 1 or 3. Set it before the first installation |
| `cores` | `2` | vCPUs of a node |
| `memory` | `4Gi` | Memory of a node, at least 3Gi |
| `memoryRequest` | `2Gi` | What the host sets aside for a node. Less than `memory` fits more nodes on a host, which may run out of memory and stop some. Empty means all of `memory` |
| `diskSize` | `20Gi` | Disk of a node, at least 16Gi |
| `storageClass` | empty | A persistent disk, for a single node |
| `external` | `false` | Publish the API through a load balancer |
| `host` | empty | Name or address for access from outside. It goes into the certificate, so set it before the first installation |
| `nameservers` | `1.1.1.1`, `8.8.8.8` | DNS servers of the nodes. The resolver of the hosting cluster often lies in 10.96.0.0/12, which is the Service range of the new cluster |
| `args` | none | More kernel arguments of kuberoot, such as `kuberoot.registry-mirror=docker.io=https://hub-cache.example` |
| `image`, `provisionerImage` | of this release | The boot image and the controller that installs the machines |

The Pod range 10.42.0.0/16 and the Service range 10.96.0.0/12 are fixed: the agencies refuse to touch any other address.

## Look at an installation

```bash
kubectl -n tenant-example get vmi -l app.kubernetes.io/instance=rknetes-demo
kubectl -n tenant-example logs deployment/rknetes-demo-provisioner
```

The log has one line for every change: a machine that runs from its boot media, its installation, its restart from its own disk, and the moment it is ready, or the reason why it is not.
