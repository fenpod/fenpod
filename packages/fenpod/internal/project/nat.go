package project

import (
	"regexp"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

var natRuleName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

type NatRule struct {
	Name      string
	HostPort  int
	GuestPort int
	Protocol  string
}

func StandardNATRules() []NatRule {
	return []NatRule{
		{Name: env.NATRuleName(), HostPort: env.ValidatorHostPort(), GuestPort: env.ValidatorGuestPort(), Protocol: "tcp"},
		{Name: "fenpod-agent", HostPort: 18080, GuestPort: 8080, Protocol: "tcp"},
		{Name: "rdp", HostPort: 3389, GuestPort: 3389, Protocol: "tcp"},
	}
}

func MergeMissingStandardNAT(rules []NatRule) []NatRule {
	byFwd := map[[2]int]NatRule{}
	merged := make([]NatRule, 0, len(rules)+3)
	for _, r := range rules {
		byFwd[[2]int{r.HostPort, r.GuestPort}] = r
		merged = append(merged, r)
	}
	for _, rule := range StandardNATRules() {
		key := [2]int{rule.HostPort, rule.GuestPort}
		if _, ok := byFwd[key]; ok {
			continue
		}
		merged = append(merged, rule)
		byFwd[key] = rule
	}
	return merged
}

func ResolveNATRules(p Project) []NatRule {
	if len(p.NATForwards) == 0 {
		return StandardNATRules()
	}
	if p.NetworkIncludeStandardNAT {
		return MergeMissingStandardNAT(p.NATForwards)
	}
	return append([]NatRule(nil), p.NATForwards...)
}

func parseNetworkForwards(networkTbl map[string]any) ([]NatRule, bool, error) {
	includeStandard := true
	if raw, ok := networkTbl["include_standard"]; ok {
		b, ok := raw.(bool)
		if !ok {
			return nil, false, failf("[network].include_standard must be a boolean")
		}
		includeStandard = b
	}
	forwardsRaw := networkTbl["forward"]
	if forwardsRaw == nil {
		return nil, includeStandard, nil
	}
	var items []map[string]any
	switch v := forwardsRaw.(type) {
	case []any:
		for i, item := range v {
			m := asTable(item)
			if len(m) == 0 && item != nil {
				return nil, false, failf("[network].forward[%d] must be a table", i)
			}
			items = append(items, m)
		}
	case []map[string]any:
		items = v
	default:
		return nil, false, failf("[network].forward must be an array of tables")
	}
	var rules []NatRule
	seen := map[[2]int]struct{}{}
	for i, item := range items {
		name, _ := item["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, false, failf("[network].forward[%d].name is required", i)
		}
		if !natRuleName.MatchString(name) {
			return nil, false, failf("[network].forward[%d].name must match [A-Za-z0-9][A-Za-z0-9._-]{0,63}", i)
		}
		hostPort, err := parsePort(item["host_port"], "host_port", i)
		if err != nil {
			return nil, false, err
		}
		guestPort, err := parsePort(item["guest_port"], "guest_port", i)
		if err != nil {
			return nil, false, err
		}
		protocol := "tcp"
		if raw, ok := item["protocol"]; ok && raw != nil {
			s, ok := raw.(string)
			if !ok || strings.TrimSpace(s) != "tcp" {
				return nil, false, failf("[network].forward[%d].protocol must be 'tcp' (only TCP is supported)", i)
			}
			protocol = "tcp"
		}
		key := [2]int{hostPort, guestPort}
		if _, ok := seen[key]; ok {
			return nil, false, failf("duplicate [network].forward host_port/guest_port %d/%d", hostPort, guestPort)
		}
		seen[key] = struct{}{}
		rules = append(rules, NatRule{Name: name, HostPort: hostPort, GuestPort: guestPort, Protocol: protocol})
	}
	return rules, includeStandard, nil
}

func parsePort(value any, field string, index int) (int, error) {
	n := 0
	switch v := value.(type) {
	case int:
		n = v
	case int64:
		n = int(v)
	case float64:
		if v != float64(int(v)) {
			return 0, failf("[network].forward[%d].%s must be an integer port", index, field)
		}
		n = int(v)
	default:
		return 0, failf("[network].forward[%d].%s must be an integer port", index, field)
	}
	if n < 1 || n > 65535 {
		return 0, failf("[network].forward[%d].%s must be between 1 and 65535", index, field)
	}
	return n, nil
}
