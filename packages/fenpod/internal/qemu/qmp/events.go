package qmp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// Event is one async QMP notification (SHUTDOWN, RESET, STOP, GUEST_PANICKED, …).
type Event struct {
	Name   string
	Data   map[string]any
	Guest  bool // true when the guest initiated the action (when QEMU reports it)
	Reason string
	Raw    map[string]any
}

// IsGuestReboot is a guest-initiated reboot that should nudge install handoff.
// STOP is intentionally excluded: host pause, panic=pause, and debugger stops all
// emit STOP with empty reason; SHUTDOWN/RESET already carry the guest signal.
func (e Event) IsGuestReboot() bool {
	switch e.Name {
	case "RESET":
		return e.Guest || e.Reason == "guest-reset"
	case "SHUTDOWN", "POWERDOWN":
		return e.Guest && (e.Reason == "guest-reset" || e.Reason == "guest-shutdown" || e.Reason == "")
	default:
		return false
	}
}

// IsGuestPanic reports GUEST_PANICKED / GUEST_CRASHLOADED.
func (e Event) IsGuestPanic() bool {
	return e.Name == "GUEST_PANICKED" || e.Name == "GUEST_CRASHLOADED"
}

// IsHostDriven is a host QMP/signal action (ignore for install handoff).
// Under -action reboot=shutdown, host system_reset emits SHUTDOWN with
// reason=host-qmp-system-reset (not RESET).
func (e Event) IsHostDriven() bool {
	switch e.Reason {
	case "host-qmp-system-reset", "host-qmp-quit", "host-signal", "host-ui", "host-error":
		return true
	}
	return (e.Name == "RESET" || e.Name == "SHUTDOWN") && !e.Guest && e.Reason != "guest-reset" && e.Reason != "guest-shutdown"
}

// Listener is a long-lived QMP session that only consumes async events.
// Compatible with every QEMU profile (HVF ARM, KVM amd64, KVM arm64).
type Listener struct {
	Events <-chan Event

	cancel    context.CancelFunc
	done      chan struct{}
	closeOnce sync.Once
	errMu     sync.Mutex
	err       error
}

// Listen opens socketPath, negotiates QMP, and forwards events until Close or ctx cancel.
func Listen(ctx context.Context, socketPath string) (*Listener, error) {
	conn, err := net.DialTimeout("unix", socketPath, 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("qmp listen dial %s: %w", socketPath, err)
	}
	if err := negotiate(conn, 5*time.Second); err != nil {
		_ = conn.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	out := make(chan Event, 32)
	l := &Listener{Events: out, cancel: cancel, done: make(chan struct{})}
	go l.loop(ctx, conn, out) // out is bidirectional in the loop
	return l, nil
}

// Close stops the listener and waits for the read loop to exit. Safe to call twice.
func (l *Listener) Close() {
	if l == nil {
		return
	}
	l.closeOnce.Do(func() {
		l.cancel()
		<-l.done
	})
}

// Err returns the terminal read error (nil on clean cancel).
func (l *Listener) Err() error {
	if l == nil {
		return nil
	}
	l.errMu.Lock()
	defer l.errMu.Unlock()
	return l.err
}

func (l *Listener) loop(ctx context.Context, conn net.Conn, out chan Event) {
	defer close(l.done)
	defer close(out)
	defer conn.Close()

	buf := make([]byte, 0, 8192)
	tmp := make([]byte, 4096)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, err := conn.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				idx := indexByte(buf, '\n')
				if idx < 0 {
					break
				}
				line := trimSpaceBytes(buf[:idx])
				buf = buf[idx+1:]
				if len(line) == 0 {
					continue
				}
				var obj map[string]any
				if err := json.Unmarshal(line, &obj); err != nil {
					continue
				}
				evName, _ := obj["event"].(string)
				if evName == "" {
					// Skip command replies if any; this session never sends commands.
					continue
				}
				ev := parseEvent(obj)
				select {
				case out <- ev:
				case <-ctx.Done():
					return
				default:
					// Drop oldest on overflow: prefer newest signal.
					select {
					case <-out:
					default:
					}
					select {
					case out <- ev:
					default:
					}
				}
			}
		}
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			l.errMu.Lock()
			l.err = err
			l.errMu.Unlock()
			return
		}
	}
}

func parseEvent(obj map[string]any) Event {
	name, _ := obj["event"].(string)
	data, _ := obj["data"].(map[string]any)
	ev := Event{Name: name, Data: data, Raw: obj}
	if data != nil {
		if g, ok := data["guest"].(bool); ok {
			ev.Guest = g
		}
		if r, ok := data["reason"].(string); ok {
			ev.Reason = r
		}
	}
	return ev
}

func indexByte(b []byte, c byte) int {
	for i := range b {
		if b[i] == c {
			return i
		}
	}
	return -1
}

// FormatEvent is a short log line for install-boot.log / wait-guest.
func FormatEvent(e Event) string {
	parts := []string{e.Name}
	if e.Guest {
		parts = append(parts, "guest=true")
	}
	if e.Reason != "" {
		parts = append(parts, "reason="+e.Reason)
	}
	return strings.Join(parts, " ")
}
