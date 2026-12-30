"""Derive the RKNetes node profile from the pinned kuberoot edge profile."""
import pathlib
import re
import sys

profile = pathlib.Path(sys.argv[1]).read_text()
assert '  name: edge\n' in profile
profile = profile.replace('  name: edge\n', '  name: rknetes\n', 1)
profile = profile.replace('/usr/bin/kube-apiserver', '/usr/bin/eo-server')
profile = profile.replace('/usr/bin/kube-scheduler', '/usr/bin/gosplan')
profile = profile.replace('/usr/bin/kubelet', '/usr/bin/uchastkovy')
profile = profile.replace('/usr/bin/etcd\n', '/usr/bin/prochee\n')
profile = profile.replace('/usr/bin/kube-controller-manager', '/usr/bin/kru')
profile = profile.replace('/usr/bin/kube-proxy', '/usr/bin/pochta')
profile = profile.replace('- /usr/bin/eo-server\n', '- /usr/bin/eo-server\n        - --audit-policy-file=/usr/share/rknetes/audit-policy.yaml\n        - --audit-log-path=/var/log/rknetes-audit.json\n        - --audit-log-maxsize=10\n        - --audit-log-maxbackup=2\n        - --audit-log-maxage=7\n')
# The base's own audit flags come later in the list and would win, so the
# terminology annotation would never reach the file above.
base = re.compile(r"^ +- --audit-(policy-file=\{\{|log-(path=/var/log/kuberoot/|maxsize=50$|maxbackup=3$)).*\n", re.M)
profile, dropped = base.subn('', profile)
assert dropped in (0, 4), 'the audit flags of the base changed'
assert profile.count('--audit-log-path=') == 1
# Component flags and structured versions retain upstream semantics.
sys.stdout.write(profile)
