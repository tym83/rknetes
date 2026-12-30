# Installing RKNetes

[Русская версия](INSTALL.ru.md) · [What RKNetes is](README.md)

RKNetes is a Kubernetes distribution, so installing it means getting a new cluster whose machines boot its image. The agencies that restrict things run inside that cluster and act only in namespaces that you mark for them. The cluster you install it from stays as it is.

## What you will get

| Application | What it gives you | Cozystack | Any Kubernetes | Your own computer |
|---|---|---|---|---|
| RKNetes | A cluster of the distribution on virtual machines that boot its image, with Cilium and the agencies running | yes | yes, with KubeVirt | on Linux with KVM, in kind |
| RKNetes Handbook | This documentation as a site | yes | yes | with Docker |
| RKNetes Lab | Five exercises that run the agencies' code in the browser, without a cluster | yes | yes | with Docker |
| RKNetes Workbench | The three in one order | yes | no: it needs Flux and the catalog of Cozystack; install the three | no |

The images are for x86-64 processors, except those of the handbook, the labs and the provisioner, which also run on arm64.

## In Cozystack

### What you need

- Cozystack 1.7.1 or later, the first release whose `cozypkg` checks the signature of a repository.
- For connecting it, administrator access to the Cozystack cluster, and the command `flux`, which `cozypkg` calls. The [Flux documentation](https://fluxcd.io/flux/installation/#install-the-flux-cli) says how to install it. For ordering, the kubeconfig of a tenant or the role `super-admin` in it. The role `admin` covers only the applications that come with Cozystack.
- For a cluster, virtual machines in Cozystack. A node requests 2 GiB of memory unless you change `memoryRequest`, and may use 4 GiB. It takes no volume unless you choose a storage class; its disk then lies on the host that runs it, 20 GiB at most.
- Access from the nodes to the internet: they pull images from docker.io, quay.io, registry.k8s.io and ghcr.io, get add-ons such as CoreDNS from kuberoot-dev.github.io, and ask the DNS servers 1.1.1.1 and 8.8.8.8 unless you name others in `nameservers`.

### Get cozypkg

Linux, amd64 (for arm64 replace `amd64` in all names):

```bash
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-linux-amd64.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
sha256sum --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-linux-amd64.tar.gz cozypkg
sudo install cozypkg /usr/local/bin/
```

macOS, Apple silicon (for Intel replace `arm64` with `amd64`):

```bash
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-darwin-arm64.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
shasum -a 256 --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-darwin-arm64.tar.gz cozypkg
sudo install cozypkg /usr/local/bin/
```

### Administrator: connect the repository

```bash
cozypkg tap oci://ghcr.io/tym83/rknetes/catalog:v0.1.0
```

This registers the repository and installs nothing. To put its applications into the catalog, create a `Package`:

```bash
kubectl apply -f - <<'YAML'
apiVersion: cozystack.io/v1alpha1
kind: Package
metadata:
  name: rknetes.apps
spec:
  variant: default
YAML
```

`cozypkg add rknetes.apps` creates the same `Package` after asking for the variant. Version 1.8.1 can also ask about packages of the platform itself that this catalog does not need, such as `cozystack.keycloak`, and Enter installs them. If you see such a question, press Ctrl-C: nothing is created before the last answer. The manifest asks nothing.

The applications are there when this lists four:

```bash
kubectl get applicationdefinitions | grep rknetes
```

The API server of Cozystack then restarts to learn the new kinds, which takes up to three minutes. Until it is done, an order can fail with `no matches for kind`. Wait for it:

```bash
until kubectl api-resources --api-group=apps.cozystack.io 2>/dev/null | grep rknetes; do sleep 5; done
kubectl -n cozy-system rollout status deployment/cozystack-api
```

### Tenant: order a cluster

In the dashboard, open **Kubernetes Distributions** in the catalog, choose **RKNetes**, give it a name and press the button that creates it. All settings have defaults, which give a cluster of one node.

The same as a manifest, for a tenant called `example`:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: Rknetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  nodes: 1
```

The cluster is ready when its kubeconfig exists:

```bash
kubectl -n tenant-example wait tenantsecret/rknetes-demo-admin-kubeconfig --for=create --timeout=20m
```

A tenant reads Secrets of its applications as `tenantsecret`; `kubectl get secret` is forbidden to it. For the handbook and the labs, order `RknetesHandbook` and `RknetesLab` in the same way, or all three with `RknetesWorkbench`.

### Use the cluster

From your computer, through the Cozystack cluster:

```bash
kubectl -n tenant-example get tenantsecret rknetes-demo-admin-kubeconfig -o jsonpath='{.data.admin\.svc}' \
  | base64 -d | sed 's#server: .*#server: https://127.0.0.1:6443#' >rknetes.conf
kubectl -n tenant-example port-forward deployment/rknetes-demo-provisioner 6443:6443
```

Forwarding a port, here and below, takes the rights of a platform administrator: the roles of a tenant do not include it. In another terminal:

```bash
kubectl --kubeconfig rknetes.conf get nodes
kubectl --kubeconfig rknetes.conf -n rknet-system get стручки
```

The API answers first. Cilium and the agencies follow within a few minutes, while their images are pulled; when all are there, the second command lists `maxlet`, `release`, `rknet-admission`, `rknet-controller`, `tspu` and `watch-office` as `Running`.

Pods of the same tenant use the key `admin.svc` of that Secret as it is. For an address of its own, order the cluster with `external: true`; the key `admin.conf` then holds a kubeconfig that works from anywhere the address is reached.

[RKNetes in Cozystack](marketplace/repos/rknetes/packages/apps/rknetes/README.md) continues with a first restriction, and explains the settings.

The handbook and the labs get an address when you set their `host`. Without one, `kubectl -n tenant-example port-forward service/rknetes-lab-demo 8080:80` opens the labs at http://127.0.0.1:8080/lab/.

### Update and remove

To update, the administrator runs `cozypkg tap` with the new version. Running clusters follow in part: the provisioner is replaced at once, while a virtual machine keeps the image it started from until it is restarted.

A tenant removes an order in the dashboard, or with

```bash
kubectl -n tenant-example delete rkneteses.apps.cozystack.io demo
```

This deletes the machines with their disks, and the kubeconfig. The administrator takes the applications out of the catalog with

```bash
cozypkg del rknetes.apps
cozypkg untap rknetes.apps
```

Remove the orders first: afterwards nothing manages them any more.

## On any Kubernetes

### A cluster on KubeVirt

A node of RKNetes is a whole machine, so inside another Kubernetes cluster it needs [KubeVirt](https://kubevirt.io), which runs virtual machines as Pods. The hosts need `/dev/kvm` and x86-64 processors, and you need Helm 3.8 or later. If KubeVirt is not installed yet, an administrator installs it:

```bash
kubectl apply -f https://github.com/kubevirt/kubevirt/releases/download/v1.9.0/kubevirt-operator.yaml
kubectl apply -f https://github.com/kubevirt/kubevirt/releases/download/v1.9.0/kubevirt-cr.yaml
kubectl -n kubevirt wait kubevirt/kubevirt --for=condition=Available --timeout=15m
```

After that you need rights in one namespace only:

```bash
helm install demo oci://ghcr.io/tym83/rknetes/charts/rknetes --version 0.1.0 \
  --namespace rknetes --create-namespace
kubectl -n rknetes wait secret/demo-admin-kubeconfig --for=create --timeout=20m
```

Its API:

```bash
kubectl -n rknetes get secret demo-admin-kubeconfig -o jsonpath='{.data.admin\.svc}' \
  | base64 -d | sed 's#server: .*#server: https://127.0.0.1:6443#' >rknetes.conf
kubectl -n rknetes port-forward deployment/demo-provisioner 6443:6443
```

In another terminal:

```bash
kubectl --kubeconfig rknetes.conf get nodes
kubectl --kubeconfig rknetes.conf -n rknet-system get стручки
```

The settings of the application are the values of the chart, for example `--set nodes=3`. `storageClass` also needs KubeVirt's [Containerized Data Importer](https://github.com/kubevirt/containerized-data-importer), which Cozystack includes.

`helm uninstall demo --namespace rknetes` removes the cluster with everything in it.

### The handbook and the labs

They need nothing but a cluster:

```bash
helm install rknetes-handbook oci://ghcr.io/tym83/rknetes/charts/rknetes-handbook --version 0.1.0 --namespace rknetes --create-namespace --wait
helm install rknetes-lab oci://ghcr.io/tym83/rknetes/charts/rknetes-lab --version 0.1.0 --namespace rknetes --wait
kubectl -n rknetes port-forward service/rknetes-lab 8080:80
```

The labs are then at http://127.0.0.1:8080/lab/.

## On your own computer

### The labs and the handbook

```bash
docker run --rm -p 127.0.0.1:8080:8080 ghcr.io/tym83/rknetes/site:v0.1.0
```

Open http://127.0.0.1:8080/. Ctrl-C ends it.

### A cluster

This needs Linux on an x86-64 processor with KVM, Docker, [kind](https://kind.sigs.k8s.io), kubectl and Helm, 8 GiB of free memory and 30 GB of free disk. Check that KVM is there, and make a cluster to install from:

```bash
ls -l /dev/kvm
kind create cluster --name kind
docker exec kind-control-plane sysctl -w net.ipv4.conf.all.proxy_arp=1
```

The last command lets the node of kind answer ARP requests for the Pods. Without it the virtual machine starts, but no other Pod reaches it. Then follow [A cluster on KubeVirt](#a-cluster-on-kubevirt) from its first command. `kind delete cluster --name kind` removes everything.

## When it does not work

`rknetes-demo` and `tenant-example` stand for your release and its namespace.

**The kubeconfig does not appear.** The provisioner says what it is waiting for. Its log has one line for every change of a machine:

```bash
kubectl -n tenant-example logs deployment/rknetes-demo-provisioner
```

- It stays at `not started`: look at the machine and its Pod with `kubectl -n tenant-example get vmi,pods` and `kubectl -n tenant-example get events --sort-by=.lastTimestamp`. A message with `exceeded quota` means that the quota of the namespace is too small for the machine. `Insufficient devices.kubevirt.io/kvm` means that no host has `/dev/kvm`.
- It stays at `no answer`: the first boot can take some minutes on a busy host. If it still gets no answer after ten, although `kubectl -n tenant-example logs -l kubevirt.io=virt-launcher -c guest-console-log --tail=-1 | grep eth0` shows the address of the node, the network does not carry traffic from Pods to the machine. [On kind](#a-cluster) one setting repairs that.

**Nodes stay `NotReady`, or there is no `rknet-system`.** The nodes can't pull images. Look at the events with `kubectl --kubeconfig rknetes.conf get events --all-namespaces --sort-by=.lastTimestamp`. When the names of the registries are not resolved, set `nameservers` to DNS servers that the machines reach.

**`kubectl port-forward service/rknetes-demo` says `invalid service ... Service is defined without a selector`.** Forward to `deployment/rknetes-demo-provisioner`, as above. It passes connections on to the nodes.

**`kubectl port-forward` says `unable to listen on any of the requested ports`.** Something on your computer uses port 6443 already. Take another one in both places, for example `26443:6443` and `https://127.0.0.1:26443`.

**A restriction does nothing.** The agencies act only in namespaces with the label `rknetes.su/lab=true`. A ThrottlePolicy also needs the two Pods to be on different nodes.

**`kubectl exec` is refused with `Звонки ограничены`, "calls are restricted".** That is a CallRestriction in this namespace, and it works as designed. Delete it, or go through the [MAX gateway](docs/design.md).

**The cluster is empty after a restart.** A single node without a `storageClass` gets a new disk with every new instance of its virtual machine. [What happens to the data](marketplace/repos/rknetes/packages/apps/rknetes/README.md#what-happens-to-the-data) says how to avoid it.

If none of this helps, [open an issue](https://github.com/tym83/rknetes/issues) with the log of the provisioner.
