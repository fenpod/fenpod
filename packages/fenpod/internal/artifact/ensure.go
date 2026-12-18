package artifact

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

var (
	ownedMu   sync.Mutex
	owned     *Server
	ownedRefs int
)

// EnsureResult is the outcome of Ensure / Acquire.
type EnsureResult struct {
	Port     int
	Reused   bool
	Replaced bool
	Server   *Server // non-nil when this call started/replaced the in-process listener
}

// Ensure starts (or reuses) artifact HTTP on the configured port with the given roots.
// If another listener is healthy but cannot serve the workspace root, it is replaced.
// Prefer Acquire for apply pipelines so nested steps share one listener.
func Ensure(roots Roots) (EnsureResult, error) {
	return ensure(roots, false)
}

// Acquire is Ensure plus a refcount. Release stops the listener only when the last
// Acquire finishes — matching Python's "keep artifact HTTP up for the whole apply".
func Acquire(roots Roots) (release func(), res EnsureResult, err error) {
	res, err = ensure(roots, true)
	if err != nil {
		return func() {}, res, err
	}
	release = func() {
		ownedMu.Lock()
		if ownedRefs > 0 {
			ownedRefs--
		}
		var s *Server
		if ownedRefs == 0 && owned != nil {
			s = owned
			owned = nil
		}
		ownedMu.Unlock()
		if s != nil {
			s.httpClose()
		}
	}
	return release, res, nil
}

func ensure(roots Roots, acquire bool) (EnsureResult, error) {
	if !env.ArtifactHTTPEnabled() {
		return EnsureResult{}, fmt.Errorf("artifact HTTP disabled (FENPOD_ARTIFACT_HTTP=0)")
	}
	port := env.ArtifactHTTPPort()
	if roots.HarnessRoot == "" {
		return EnsureResult{}, fmt.Errorf("artifact HTTP requires HarnessRoot")
	}
	harnessAbs, err := filepath.Abs(roots.HarnessRoot)
	if err != nil {
		return EnsureResult{}, err
	}
	roots.HarnessRoot = harnessAbs
	if roots.WorkspaceRoot != "" {
		wsAbs, err := filepath.Abs(roots.WorkspaceRoot)
		if err != nil {
			return EnsureResult{}, err
		}
		roots.WorkspaceRoot = wsAbs
	}
	if roots.ProgressDir != "" {
		if err := os.MkdirAll(roots.ProgressDir, 0o755); err != nil {
			return EnsureResult{}, err
		}
	}

	if healthOK(port) {
		ok, probeErr := workspaceServed(port, roots.WorkspaceRoot)
		if probeErr == nil && ok {
			if acquire {
				ownedMu.Lock()
				ownedRefs++
				ownedMu.Unlock()
			}
			return EnsureResult{Port: port, Reused: true}, nil
		}
		srv, err := replaceOwned(port, roots, acquire)
		if err != nil {
			return EnsureResult{}, err
		}
		return EnsureResult{Port: port, Replaced: true, Server: srv}, nil
	}

	srv, err := startOwned(port, roots, acquire)
	if err != nil {
		return EnsureResult{}, err
	}
	return EnsureResult{Port: port, Server: srv}, nil
}

// replaceOwned stops the current listener (preserving Acquire refs) and starts a new one.
func replaceOwned(port int, roots Roots, acquire bool) (*Server, error) {
	ownedMu.Lock()
	old := owned
	refs := ownedRefs
	owned = nil
	ownedMu.Unlock()
	if old != nil {
		old.httpClose()
	}
	if err := killForeignListeners(port); err != nil {
		return nil, fmt.Errorf("replace artifact HTTP on :%d: %w", port, err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !portInUse(port) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	srv, err := NewServer(port, roots)
	if err != nil {
		return nil, err
	}
	srv.Start()
	if err := waitHealthy(port, 5*time.Second); err != nil {
		srv.httpClose()
		return nil, err
	}
	ownedMu.Lock()
	owned = srv
	if acquire {
		if refs == 0 {
			ownedRefs = 1
		} else {
			ownedRefs = refs + 1
		}
	} else {
		ownedRefs = refs
	}
	ownedMu.Unlock()
	return srv, nil
}

func startOwned(port int, roots Roots, acquire bool) (*Server, error) {
	if err := killForeignListeners(port); err != nil {
		// Port free is OK (no listeners).
		if portInUse(port) {
			return nil, err
		}
	}
	srv, err := NewServer(port, roots)
	if err != nil {
		return nil, err
	}
	srv.Start()
	if err := waitHealthy(port, 5*time.Second); err != nil {
		srv.httpClose()
		return nil, err
	}
	ownedMu.Lock()
	owned = srv
	if acquire {
		ownedRefs = 1
	} else {
		ownedRefs = 0
	}
	ownedMu.Unlock()
	return srv, nil
}

func healthOK(port int) bool {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func waitHealthy(port int, d time.Duration) error {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if healthOK(port) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("artifact HTTP not healthy on :%d", port)
}

func workspaceServed(port int, workspaceRoot string) (bool, error) {
	if strings.TrimSpace(workspaceRoot) == "" {
		return true, nil
	}
	probeDir := filepath.Join(workspaceRoot, ".fenpod")
	if err := os.MkdirAll(probeDir, 0o755); err != nil {
		return false, err
	}
	token := fmt.Sprintf("fenpod-artifact-probe-%d", time.Now().UnixNano())
	probePath := filepath.Join(probeDir, ".artifact-http-probe")
	if err := os.WriteFile(probePath, []byte(token), 0o644); err != nil {
		return false, err
	}
	defer os.Remove(probePath)

	client := &http.Client{Timeout: 2 * time.Second}
	url := fmt.Sprintf("http://127.0.0.1:%d/workspace/.fenpod/.artifact-http-probe", port)
	resp, err := client.Get(url)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return false, err
	}
	return string(body) == token, nil
}

func portInUse(port int) bool {
	ln, err := net.Listen("tcp", "0.0.0.0:"+strconv.Itoa(port))
	if err != nil {
		return true
	}
	_ = ln.Close()
	return false
}

func killForeignListeners(port int) error {
	pids, err := listenerPIDs(port)
	if err != nil {
		return err
	}
	self := os.Getpid()
	var foreign []int
	for _, pid := range pids {
		if pid == self {
			continue
		}
		foreign = append(foreign, pid)
	}
	if len(foreign) == 0 {
		return nil
	}
	for _, pid := range foreign {
		proc, err := os.FindProcess(pid)
		if err != nil {
			continue
		}
		_ = proc.Signal(os.Interrupt)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		alive := false
		for _, pid := range foreign {
			if processAlive(pid) {
				alive = true
				break
			}
		}
		if !alive {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, pid := range foreign {
		proc, err := os.FindProcess(pid)
		if err != nil {
			continue
		}
		_ = proc.Kill()
	}
	return nil
}

// freePort stops the in-process server and foreign listeners (tests / legacy).
func freePort(port int) error {
	ownedMu.Lock()
	s := owned
	owned = nil
	ownedRefs = 0
	ownedMu.Unlock()
	if s != nil {
		s.httpClose()
	}
	if err := killForeignListeners(port); err != nil {
		return err
	}
	if portInUse(port) {
		return fmt.Errorf("port %d still busy after stopping in-process server", port)
	}
	return nil
}

func listenerPIDs(port int) ([]int, error) {
	if runtime.GOOS == "windows" {
		return nil, fmt.Errorf("freePort: unsupported on windows host")
	}
	out, err := exec.Command("lsof", "-nP", "-tiTCP:"+strconv.Itoa(port), "-sTCP:LISTEN").Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
			return nil, nil
		}
		return nil, err
	}
	var pids []int
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		pid, err := strconv.Atoi(line)
		if err != nil {
			continue
		}
		pids = append(pids, pid)
	}
	return pids, nil
}

func processAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.Signal(0)) == nil
}
