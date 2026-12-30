# RKNetes Workbench

Orders an RKNetes cluster, the handbook, and the labs as one application. Each part is a separate release, `rknetes-workbench-<name>-cluster`, `-handbook`, and `-lab`, and each can be left out.

The administrator's kubeconfig is in the Secret `rknetes-workbench-<name>-cluster-admin-kubeconfig`. If the data in the cluster matters, set `storageClass` for one node, or order three nodes: without either, the cluster starts empty when its virtual machine restarts. The other settings of the cluster keep the defaults of the RKNetes application. For different ones, order that application by itself.
