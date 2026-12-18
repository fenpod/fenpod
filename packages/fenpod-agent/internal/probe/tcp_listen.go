package probe

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

const tcpListenDialTimeout = 2 * time.Second

// evalTCPListen is OK when every port accepts a TCP connection on 127.0.0.1.
func evalTCPListen(ports []int) (bool, string) {
	if len(ports) == 0 {
		return false, "no ports to probe"
	}
	var closed []string
	for _, p := range ports {
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(p))
		conn, err := net.DialTimeout("tcp", addr, tcpListenDialTimeout)
		if err != nil {
			closed = append(closed, strconv.Itoa(p))
			continue
		}
		_ = conn.Close()
	}
	listening := len(ports) - len(closed)
	detail := fmt.Sprintf("%d/%d listening", listening, len(ports))
	if len(closed) > 0 {
		detail += " (closed: " + strings.Join(closed, ",") + ")"
	}
	return len(closed) == 0, detail
}
