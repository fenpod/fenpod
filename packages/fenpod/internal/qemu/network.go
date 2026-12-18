package qemu

import (
	"fmt"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func UserNetdevWithForwards(rules []project.NatRule, netdevID string) string {
	if netdevID == "" {
		netdevID = "net0"
	}
	parts := []string{"user", "id=" + netdevID}
	for _, rule := range rules {
		if !strings.EqualFold(rule.Protocol, "tcp") {
			continue
		}
		parts = append(parts, fmt.Sprintf("hostfwd=tcp::%d-:%d", rule.HostPort, rule.GuestPort))
	}
	return strings.Join(parts, ",")
}
