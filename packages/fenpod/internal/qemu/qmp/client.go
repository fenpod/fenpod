package qmp

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"time"
)

// Result is one QMP command outcome.
type Result struct {
	OK          bool
	ReturnValue any
	Error       string
}

func recvResponse(conn net.Conn, timeout time.Duration) (map[string]any, error) {
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	buf := make([]byte, 0, 8192)
	tmp := make([]byte, 4096)
	for {
		n, err := conn.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				idx := -1
				for i, b := range buf {
					if b == '\n' {
						idx = i
						break
					}
				}
				if idx < 0 {
					break
				}
				line := buf[:idx]
				buf = buf[idx+1:]
				line = trimSpaceBytes(line)
				if len(line) == 0 {
					continue
				}
				var obj map[string]any
				if err := json.Unmarshal(line, &obj); err != nil {
					continue
				}
				if _, hasRet := obj["return"]; hasRet {
					return obj, nil
				}
				if _, hasErr := obj["error"]; hasErr {
					return obj, nil
				}
			}
		}
		if err != nil {
			return nil, err
		}
	}
}

func trimSpaceBytes(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\r') {
		b = b[1:]
	}
	for len(b) > 0 {
		c := b[len(b)-1]
		if c == ' ' || c == '\t' || c == '\r' {
			b = b[:len(b)-1]
			continue
		}
		break
	}
	return b
}

func negotiate(conn net.Conn, timeout time.Duration) error {
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	greeting := make([]byte, 8192)
	n, err := conn.Read(greeting)
	if err != nil {
		return fmt.Errorf("QMP greeting: %w", err)
	}
	if !containsQMP(greeting[:n]) {
		return fmt.Errorf("not a QMP socket")
	}
	if _, err := conn.Write([]byte(`{"execute":"qmp_capabilities"}` + "\n")); err != nil {
		return err
	}
	body, err := recvResponse(conn, timeout)
	if err != nil {
		return err
	}
	if _, ok := body["error"]; ok {
		return fmt.Errorf("qmp_capabilities failed")
	}
	if _, ok := body["return"]; !ok {
		return fmt.Errorf("qmp_capabilities: unexpected reply")
	}
	return nil
}

func containsQMP(b []byte) bool {
	return stringIndex(b, []byte(`"QMP"`)) >= 0
}

func stringIndex(hay, needle []byte) int {
	for i := 0; i+len(needle) <= len(hay); i++ {
		ok := true
		for j := range needle {
			if hay[i+j] != needle[j] {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

// Execute runs one QMP command on a UNIX monitor socket.
func Execute(socketPath, execute string, arguments map[string]any, timeout time.Duration) Result {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	st, err := os.Stat(socketPath)
	if err != nil || st.Mode()&os.ModeSocket == 0 {
		// ModeSocket check is unreliable on some platforms; try dial anyway if path exists.
		if err != nil {
			return Result{OK: false, Error: fmt.Sprintf("QMP monitor not reachable (%s)", socketPath)}
		}
	}
	conn, err := net.DialTimeout("unix", socketPath, 5*time.Second)
	if err != nil {
		return Result{OK: false, Error: fmt.Sprintf("QMP monitor not reachable (%s): %v", socketPath, err)}
	}
	defer conn.Close()
	if err := negotiate(conn, minDuration(5*time.Second, timeout)); err != nil {
		return Result{OK: false, Error: err.Error()}
	}
	payload := map[string]any{"execute": execute}
	if arguments != nil {
		payload["arguments"] = arguments
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return Result{OK: false, Error: err.Error()}
	}
	raw = append(raw, '\n')
	if _, err := conn.Write(raw); err != nil {
		return Result{OK: false, Error: err.Error()}
	}
	body, err := recvResponse(conn, timeout)
	if err != nil {
		return Result{OK: false, Error: fmt.Sprintf("QMP %s timed out: %v", execute, err)}
	}
	if errObj, ok := body["error"]; ok {
		msg := fmt.Sprint(errObj)
		if m, ok := errObj.(map[string]any); ok {
			if d, ok := m["desc"].(string); ok && d != "" {
				msg = d
			}
		}
		return Result{OK: false, Error: msg}
	}
	return Result{OK: true, ReturnValue: body["return"]}
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
