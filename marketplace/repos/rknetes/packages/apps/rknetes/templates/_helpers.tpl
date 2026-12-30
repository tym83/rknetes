{{- define "rknetes.selector" -}}
app.kubernetes.io/name: rknetes
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "rknetes.labels" -}}
{{ include "rknetes.selector" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /* Mebibytes in a quantity such as 2Gi or 1536Mi; the schema allows only these two units. */ -}}
{{- define "rknetes.mebibytes" -}}
{{- if hasSuffix "Gi" . -}}{{ mul 1024 (trimSuffix "Gi" . | int) }}{{- else -}}{{ trimSuffix "Mi" . | int }}{{- end -}}
{{- end }}

{{- /* What can't work is refused here, before a virtual machine starts. */ -}}
{{- define "rknetes.check" -}}
{{- $v := .Values }}
{{- if lt (include "rknetes.mebibytes" $v.memory | int) 3072 }}
{{- fail (printf "memory is %s, and a node of RKNetes needs at least 3Gi" $v.memory) }}
{{- end }}
{{- if and $v.memoryRequest (gt (include "rknetes.mebibytes" $v.memoryRequest | int) (include "rknetes.mebibytes" $v.memory | int)) }}
{{- fail (printf "memoryRequest is %s, more than memory, %s" $v.memoryRequest $v.memory) }}
{{- end }}
{{- if lt (trimSuffix "Gi" $v.diskSize | int) 16 }}
{{- fail (printf "diskSize is %s, and a node of RKNetes needs at least 16Gi" $v.diskSize) }}
{{- end }}
{{- if and $v.storageClass (gt (int $v.nodes) 1) }}
{{- fail "storageClass works with one node: a restarted virtual machine has a new address, and the cluster store of several nodes knows its members by theirs" }}
{{- end }}
{{- if gt (len .Release.Name) 50 }}
{{- fail (printf "the name %s is too long: node names are made from it, and 50 characters is the most that fits" .Release.Name) }}
{{- end }}
{{- range $v.args }}
{{- if regexMatch "^kuberoot\\.(pod-network|pod-cidr|service-cidr|distro|nameserver)(=|$)" . }}
{{- fail (printf "%s can't be changed: the agencies and their network are built for one value" .) }}
{{- end }}
{{- end }}
{{- end }}

{{- /*
The kernel arguments of every node. The ranges are the ones that the agencies'
code names. The nodes don't take the DNS server of their host, because its
address may lie in the nested Service range, as it does in Cozystack.
kuberoot.distro picks the packages that kuberoot installs into a new cluster:
those of edge are CoreDNS, metrics-server and a local storage class.
*/ -}}
{{- define "rknetes.args" -}}
{{- $args := list "kuberoot.pod-network=none" "kuberoot.pod-cidr=10.42.0.0/16" "kuberoot.service-cidr=10.96.0.0/12" "kuberoot.distro=edge" (printf "kuberoot.nameserver=%s" (join "," .Values.nameservers)) }}
{{- join " " (concat $args .Values.args) }}
{{- end }}
