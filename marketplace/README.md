# The RKNetes catalog for Cozystack

[Русская версия](README.ru.md)

This directory is a package repository for the [Cozystack](https://cozystack.io) marketplace. After an administrator connects it, tenants find four applications under **Kubernetes Distributions**:

| Application | Kind | What it installs |
|---|---|---|
| [rknetes](repos/rknetes/packages/apps/rknetes/README.md) | `Rknetes` | A cluster of the distribution on virtual machines that boot its image, with the agencies running |
| [rknetes-handbook](repos/rknetes/packages/apps/rknetes-handbook/README.md) | `RknetesHandbook` | The documentation |
| [rknetes-lab](repos/rknetes/packages/apps/rknetes-lab/README.md) | `RknetesLab` | Five exercises in the browser, without a cluster |
| [rknetes-workbench](repos/rknetes/packages/apps/rknetes-workbench/README.md) | `RknetesWorkbench` | The three in one order |

[The installation guide](../INSTALL.md) says how to connect it and how to order from it.

## Why virtual machines

RKNetes is a distribution. Its API server is built with the project's patch, its kubelet answers to `uchastkovy`, and its TSPU agent attaches an eBPF program to the interfaces of Pods. All of that is in the node, so the application boots a node.

There is no application that installs the agencies into a cluster you have. They could run in one, but their code refuses to: every program looks for a mark that says the cluster was made for this, and names 10.42.0.0/16 and 10.96.0.0/12 as the only ranges it may touch. That guard keeps the experiments away from networks that somebody uses. An application for existing clusters would have to take it out, and would still lack the node.

## The node image

[`hack/image/build.sh`](../hack/image/build.sh) builds it on any machine with Docker; [`node.yml`](../.github/workflows/node.yml) does so on a runner of GitHub Actions. The scripts are the ones that built native11 in the project's workshop: the API server and kubectl from the Kubernetes sources, kine, the renamed tools, the kernel and the root filesystem of kuberoot. [`versions.env`](../hack/image/versions.env) pins the sources by commit.

native11 was installed by hand, and the agencies afterwards from the builder's private address. A machine of the catalog has neither hands nor a builder, so three things differ:

- **The base is a newer kuberoot.** It reads the name, the arguments and the keys of a machine from a settings disk, which KubeVirt attaches.
- **The manifests are in the image.** The first node applies Cilium, the resource definitions and the agencies to its new cluster. A Pod serves the agencies' programs from the node's own file system, and every workload checks their hashes, as before.
- **The keys are made in the cluster.** The image is public, so it holds none. Cilium makes its own, and the Job `rknet-certificates` makes those of the admission server, the MAX gateway and the watch office.

The controller that installs the machines and joins them is `kuberoot-provisioner`, built unchanged from the same kuberoot commit. [Its documentation](https://github.com/kuberoot-dev/kuberoot/tree/main/marketplace) describes how a cluster comes up and how a lost node returns.

`node.yml` then boots what it built, with one node and with three, in a kind cluster with KubeVirt, by the chart of this catalog. It waits until every agency runs, and runs tests of [`hack/e2e`](../hack/e2e) in the cluster. A release publishes the same files that were booted.

## The handbook and the labs

`site/` turns the Markdown of this repository into the handbook and fails on a link that leads nowhere. `labs/office` compiles the controllers and the admission server to WebAssembly and gives them client-go's in-memory API. The applications that serve them share one image, `ghcr.io/tym83/rknetes/site`.

## Work on it

```bash
make -C marketplace check       # charts, entries, references; every check is also tried on a broken copy
make -C marketplace validate    # Cozystack's validator; tools/cozypkg.sh downloads it
make -C marketplace gen         # the catalog entries, after a change of a schema, an icon or appdefs.yaml
make -C marketplace lab-test    # builds the site and solves every lab in a browser, needs Docker
```

`tools/e2e-kind.sh` is what the workflow boots the image with.

## Publish a version

1. Set the version in `index/rknetes.yaml`, in the images of the charts, in their `version`, in `catalog.yml`, `INSTALL.md` and `INSTALL.ru.md`, and run `make -C marketplace gen check`.
2. After the merge, push the tag `catalog-vX.Y.Z`.
3. Run `gh workflow run publish.yml --ref main -f version=vX.Y.Z`. It has to run from `main`: the ref is part of the identity that signs, and the index names one identity for all versions.
4. New packages on ghcr.io are private until somebody makes them public in their settings. The last job of the workflow fails until everything is readable without an account; run that job again after the change.
