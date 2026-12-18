package agent

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

func LoadTokenFromVMDir(vmDir string) string {
	raw, err := os.ReadFile(filepath.Join(vmDir, ".fenpod", "agent-token.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func ResolveTokenForVM(vmDir string) string {
	if tok := env.AgentToken(); tok != "" {
		return tok
	}
	return LoadTokenFromVMDir(vmDir)
}

func AgentNATHostPort(vmDir string) (host string, port int) {
	host = "127.0.0.1"
	port = env.AgentHostPort()
	raw, err := os.ReadFile(filepath.Join(vmDir, "launch-spec.json"))
	if err != nil {
		return host, port
	}
	var spec struct {
		NATRules []struct {
			Name     string `json:"name"`
			HostPort int    `json:"host_port"`
		} `json:"nat_rules"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return host, port
	}
	for _, rule := range spec.NATRules {
		if rule.Name == env.AgentNATRuleName() && rule.HostPort > 0 {
			return host, rule.HostPort
		}
	}
	return host, port
}

func GuestReady(vmDir string, timeout time.Duration) bool {
	token := ResolveTokenForVM(vmDir)
	if token == "" {
		return false
	}
	host, port := AgentNATHostPort(vmDir)
	openTO := 2 * time.Second
	if timeout > 0 && timeout < openTO {
		openTO = timeout
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), openTO)
	if err != nil {
		return false
	}
	_ = conn.Close()
	client := Client{BaseURL: env.AgentBaseURL(host, port), Token: token, Timeout: timeout}
	ok, _ := client.ReadyDetail(timeout)
	return ok
}
