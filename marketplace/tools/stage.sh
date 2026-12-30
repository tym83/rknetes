#!/usr/bin/env bash
# Makes the tree that is published and installed: a copy of the repository
# whose applications use the images that belong to it.
#
#   stage.sh <directory>
#
# SITE_IMAGE, NODE_IMAGE and PROVISIONER_IMAGE are those images. A release
# passes them with their digests; without them the images in the charts stay.
set -euo pipefail

out="${1:?say where the copy goes}"
tools="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

[ ! -e "${out}/rknetes" ] || { echo "${out}/rknetes exists already" >&2; exit 1; }
mkdir -p "${out}"
cp -RL "${tools}/../repos/rknetes" "${out}/rknetes"
python3 - "${out}/rknetes/packages/apps" <<'PY'
import json
import os
import pathlib
import re
import sys

apps = pathlib.Path(sys.argv[1])
for app, key, variable in (
    ("rknetes-handbook", "image", "SITE_IMAGE"), ("rknetes-lab", "image", "SITE_IMAGE"),
    ("rknetes", "image", "NODE_IMAGE"), ("rknetes", "provisionerImage", "PROVISIONER_IMAGE"),
):
    image = os.environ.get(variable)
    if not image:
        continue
    values, schema = apps / app / "values.yaml", apps / app / "values.schema.json"
    text, n = re.subn(rf"(?m)^({key}: ).*$", lambda m: m.group(1) + image, values.read_text(encoding="utf-8"))
    if n != 1:
        sys.exit(f"{values}: found {n} times {key}, expected one")
    values.write_text(text, encoding="utf-8")
    described = json.loads(schema.read_text(encoding="utf-8"))
    described["properties"][key]["default"] = image
    schema.write_text(json.dumps(described, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
PY
# The catalog entries carry the schemas.
python3 "${tools}/gen-appdefs.py" "${out}/rknetes/packages/system/rknetes-rd" >/dev/null
echo "${out}/rknetes"
