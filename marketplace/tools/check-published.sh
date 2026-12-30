#!/usr/bin/env bash
# Fails when somebody without an account can't pull what a release published.
#
#   check-published.sh <version>
set -euo pipefail

version="${1:?say which version: vX.Y.Z}"
failed=""
for name in lab-tools node provisioner site catalog charts/rknetes charts/rknetes-handbook charts/rknetes-lab; do
  repository="tym83/rknetes/${name}"
  tag="${version}"
  [[ "${name}" != charts/* ]] || tag="${version#v}"
  token="$(curl -sS "https://ghcr.io/token?scope=repository:${repository}:pull" | python3 -c 'import json, sys; print(json.load(sys.stdin).get("token", ""))')"
  code="$(curl -sS -o /dev/null -w '%{http_code}' -H "Authorization: Bearer ${token}" \
    -H 'Accept: application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json, application/vnd.docker.distribution.manifest.list.v2+json' \
    "https://ghcr.io/v2/${repository}/manifests/${tag}")"
  echo "${code} ghcr.io/${repository}:${tag}"
  [ "${code}" = 200 ] || failed=yes
done
[ -z "${failed}" ] || { echo "make the packages public in their settings on GitHub, then run this again" >&2; exit 1; }
