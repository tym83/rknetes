package main

import (
	"context"
	"net/netip"

	"rknetes.su/rknetes/pkg/cluster"
)

// reaches says whether a Pod may open a connection to another under the
// CiliumNetworkPolicies of the namespace. It reads the parts that RKNetes's
// controllers write: egress rules by labels, and denials by labels or address.
func (o *office) reaches(ctx context.Context, from, to *cluster.Object) (bool, error) {
	policies, err := o.list(ctx, "CiliumNetworkPolicy")
	if err != nil {
		return false, err
	}
	allowed, restricted := false, false
	for i := range policies {
		spec, _ := policies[i].Object["spec"].(cluster.Map)
		if !selects(spec["endpointSelector"], from) {
			continue
		}
		if touches(spec["egressDeny"], to) {
			return false, nil
		}
		if rules, ok := spec["egress"].([]any); ok {
			restricted = true
			allowed = allowed || touches(rules, to)
		}
	}
	return allowed || !restricted, nil
}

func touches(rules any, to *cluster.Object) bool {
	list, _ := rules.([]any)
	for _, r := range list {
		rule, _ := r.(cluster.Map)
		endpoints, _ := rule["toEndpoints"].([]any)
		for _, e := range endpoints {
			if selects(e, to) {
				return true
			}
		}
		ranges, _ := rule["toCIDRSet"].([]any)
		for _, c := range ranges {
			m, _ := c.(cluster.Map)
			prefix, err := netip.ParsePrefix(cluster.String(m, "cidr"))
			address, err2 := netip.ParseAddr(cluster.String(to.Object, "status", "podIP"))
			if err == nil && err2 == nil && prefix.Contains(address) {
				return true
			}
		}
	}
	return false
}

func selects(selector any, pod *cluster.Object) bool {
	m, _ := selector.(cluster.Map)
	return cluster.Match(pod.GetLabels(), cluster.Labels(m, "matchLabels"))
}
