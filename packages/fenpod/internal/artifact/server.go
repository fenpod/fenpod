package artifact

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/fenpod/fenpod/packages/fenpod-core/handoff"
	"github.com/fenpod/fenpod/packages/fenpod-core/progress"
	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

// shaInlineLimitBytes: files at or below this size get an on-the-fly SHA-256 header.
const shaInlineLimitBytes = 64 << 20

const (
	maxBodyBytes      = 1_048_576
	guestToHostJSONL  = "guest-to-host.jsonl"
	hostToGuestJSON   = "host-to-guest.json"
	guestHandoffJSONL = "install-handoff-guest.jsonl"
)

type Roots struct {
	HarnessRoot   string
	ProgressDir   string
	WorkspaceRoot string
}

func ArtifactHTTPBaseURL() string {
	return "http://" + env.ArtifactHTTPGuestHost() + ":" + strconv.Itoa(env.ArtifactHTTPPort())
}

func HostPathToHTTPURL(hostPath, harnessRoot, workspaceRoot string) string {
	abs, err := filepath.Abs(hostPath)
	if err != nil {
		return ""
	}
	base := strings.TrimRight(ArtifactHTTPBaseURL(), "/")
	if rel := relUnder(harnessRoot, abs); rel != "" {
		return base + "/harness/" + rel
	}
	if workspaceRoot != "" {
		if rel := relUnder(workspaceRoot, abs); rel != "" {
			return base + "/workspace/" + rel
		}
	}
	if rel := relUnder(paths.HostMirrorCacheDirFrom(harnessRoot), abs); rel != "" {
		return base + "/mirror/" + rel
	}
	return ""
}

func relUnder(root, abs string) string {
	if root == "" {
		return ""
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(rootAbs, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(rel)
}

// The guest tray reads the host's progress (host-to-guest.json) through this
// server. These count the reads this process has served, so a caller can wait
// until the guest has seen what it just published instead of waiting a fixed time.
var (
	hostProgressStarted  atomic.Uint64 // reads begun
	hostProgressAnswered atomic.Uint64 // highest numbered read answered in full
)

// HostProgressReads reports how many reads of the host's progress this process
// has begun, and the highest numbered one it has answered in full. serving is
// false when this process does not run the server (another fenpod process does,
// or none): the numbers then say nothing about the guest.
func HostProgressReads() (started, answered uint64, serving bool) {
	ownedMu.Lock()
	serving = owned != nil
	ownedMu.Unlock()
	return hostProgressStarted.Load(), hostProgressAnswered.Load(), serving
}

type Server struct {
	ln    net.Listener
	http  *http.Server
	roots Roots
}

// Roots returns the configured artifact roots (for Pro mirror route packs).
func (s *Server) Roots() Roots { return s.roots }

func NewServer(port int, roots Roots) (*Server, error) {
	// Bind all interfaces like Python ArtifactHTTPServer(bind_host="0.0.0.0").
	// QEMU user-net guests reach the host via 10.0.2.2; a 127.0.0.1-only listen
	// is often unreachable from the guest on macOS.
	addr := "0.0.0.0:" + strconv.Itoa(port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	s := &Server{ln: ln, roots: roots}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/health/", s.handleHealth)
	mux.HandleFunc("/harness/", s.handleFiles)
	mux.HandleFunc("/workspace/", s.handleFiles)
	// /mirror/ routes are Fenpod Pro (host network cache) — registered via ext.
	ext.ApplyArtifactRoutes(mux, s)
	mux.HandleFunc("/probe/", s.handleProbe)
	mux.HandleFunc("/probe", s.handleProbe)
	mux.HandleFunc("/fenpod/progress/guest-to-host", s.handleGuestProgress)
	mux.HandleFunc("/fenpod/progress/host-to-guest", s.handleHostProgress)
	// Alias used by older agent hostGetURL construction.
	mux.HandleFunc("/fenpod/progress/host-to-guest.json", s.handleHostProgress)
	mux.HandleFunc(handoff.GuestToHostPath, s.handleGuestHandoff)
	s.http = &http.Server{Handler: mux}
	return s, nil
}

func (s *Server) Start() {
	go func() { _ = s.http.Serve(s.ln) }()
}

// httpClose shuts the listener without touching the Acquire refcount.
func (s *Server) httpClose() {
	if s == nil || s.http == nil {
		return
	}
	_ = s.http.Close()
}

// Stop closes the server and drops ownership (legacy Ensure callers / tests).
func (s *Server) Stop() {
	ownedMu.Lock()
	if owned == s {
		owned = nil
		ownedRefs = 0
	}
	ownedMu.Unlock()
	s.httpClose()
}

func (s *Server) Port() int {
	return s.ln.Addr().(*net.TCPAddr).Port
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "fenpod-artifact-http"})
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	u, err := url.Parse(r.URL.Path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}
	prefix := parts[0]
	rel := strings.Join(parts[1:], "/")
	var root string
	switch prefix {
	case "harness":
		root = s.roots.HarnessRoot
	case "workspace":
		root = s.roots.WorkspaceRoot
	default:
		http.NotFound(w, r)
		return
	}
	s.serveFile(w, r, root, rel)
}

// ServeFile streams a file under root for Pro mirror route packs.
func (s *Server) ServeFile(w http.ResponseWriter, r *http.Request, root, rel string) {
	s.serveFile(w, r, root, rel)
}

// PutFileWithSHA is exported for Pro VS-layout mirror uploads.
func PutFileWithSHA(dest string, body io.Reader, wantSHA string, contentLength int64) (string, error) {
	return putFileWithSHA(dest, body, wantSHA, contentLength)
}

// SafeResolveUnder is exported for Pro mirror path checks.
func SafeResolveUnder(root, rel string) string {
	return safeResolveUnder(root, rel)
}

func (s *Server) serveFile(w http.ResponseWriter, r *http.Request, root, rel string) {
	filePath := safeResolveUnder(root, rel)
	st, err := os.Stat(filePath)
	if filePath == "" || err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.Header().Set("X-Fenpod-Path", rel)
	if digest := fileTransferSHA(filePath, st.Size()); digest != "" {
		w.Header().Set(transfer.HeaderSHA256, digest)
	}
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	// Stream from disk — VS offline layouts include multi‑GB packages; ReadFile would OOM.
	f, err := os.Open(filePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

// fileTransferSHA returns a SHA-256 for transfer headers: sidecar, or inline hash for small files.
func fileTransferSHA(filePath string, size int64) string {
	if dig := transfer.ReadSidecar(filePath); dig != "" {
		return dig
	}
	if size < 0 || size > shaInlineLimitBytes {
		return ""
	}
	dig, err := transfer.DigestFile(filePath)
	if err != nil {
		return ""
	}
	return dig
}

// putFileWithSHA streams body to dest.part, verifies optional SHA/length, renames into place.
func putFileWithSHA(dest string, body io.Reader, wantSHA string, contentLength int64) (string, error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	part := dest + ".part"
	_ = os.Remove(part)
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(f, h), body)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(part)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(part)
		return "", closeErr
	}
	if written == 0 {
		_ = os.Remove(part)
		return "", fmt.Errorf("empty upload")
	}
	if contentLength > 0 && written != contentLength {
		_ = os.Remove(part)
		return "", fmt.Errorf("short upload (%d of %d bytes)", written, contentLength)
	}
	gotSHA := hex.EncodeToString(h.Sum(nil))
	if wantSHA != "" && gotSHA != wantSHA {
		_ = os.Remove(part)
		return "", fmt.Errorf("sha256 mismatch: got %s want %s", gotSHA, wantSHA)
	}
	_ = os.Remove(dest)
	if err := os.Rename(part, dest); err != nil {
		_ = os.Remove(part)
		return "", err
	}
	_ = transfer.WriteSidecar(dest, gotSHA)
	return gotSHA, nil
}

func (s *Server) handleProbe(w http.ResponseWriter, r *http.Request) {
	if !env.TransferProbeEnabled() {
		http.Error(w, "transfer probe disabled (set FENPOD_TRANSFER_PROBE=1)", http.StatusNotFound)
		return
	}
	root := s.probeRoot()
	if root == "" {
		http.Error(w, "probe root unavailable", http.StatusInternalServerError)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/probe/")
	name = strings.TrimPrefix(name, "/probe")
	name = strings.Trim(name, "/")
	if name == "" {
		name = "blob.bin"
	}
	if strings.Contains(name, "..") || strings.Contains(name, "/") || strings.Contains(name, `\`) {
		http.Error(w, "invalid probe name", http.StatusBadRequest)
		return
	}
	dest := filepath.Join(root, name)
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		s.serveFile(w, r, root, name)
	case http.MethodPut:
		wantSHA := transfer.NormalizeSHA(r.Header.Get(transfer.HeaderSHA256))
		gotSHA, err := putFileWithSHA(dest, r.Body, wantSHA, r.ContentLength)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if gotSHA != "" {
			w.Header().Set(transfer.HeaderSHA256, gotSHA)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": name, "sha256": gotSHA})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) probeRoot() string {
	if s.roots.WorkspaceRoot != "" {
		dir := filepath.Join(s.roots.WorkspaceRoot, ".fenpod", "transfer-probe")
		_ = os.MkdirAll(dir, 0o755)
		return dir
	}
	if s.roots.HarnessRoot != "" {
		dir := filepath.Join(paths.HostMirrorCacheDirFrom(s.roots.HarnessRoot), "transfer-probe")
		_ = os.MkdirAll(dir, 0o755)
		return dir
	}
	return ""
}

func (s *Server) handleGuestProgress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	root := s.progressRoot()
	if root == "" {
		http.NotFound(w, r)
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	ev, raw, err := parseProgress(body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	line, err := json.Marshal(raw)
	if err != nil {
		http.Error(w, "encode", http.StatusInternalServerError)
		return
	}
	dest := filepath.Join(root, guestToHostJSONL)
	f, err := os.OpenFile(dest, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		http.Error(w, "write", http.StatusInternalServerError)
		return
	}
	_, err = f.Write(append(line, '\n'))
	_ = f.Close()
	if err != nil {
		http.Error(w, "write", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "seq": ev.Seq, "run_id": ev.RunID, "status": ev.Status})
}

func (s *Server) handleHostProgress(w http.ResponseWriter, r *http.Request) {
	root := s.progressRoot()
	if root == "" {
		http.NotFound(w, r)
		return
	}
	dest := filepath.Join(root, hostToGuestJSON)
	switch r.Method {
	case http.MethodGet:
		// Numbered before the file is read: a read numbered after a write of the
		// file is sure to see that write.
		seq := hostProgressStarted.Add(1)
		data, err := os.ReadFile(dest)
		if err != nil {
			if os.IsNotExist(err) {
				http.NotFound(w, r)
				return
			}
			http.Error(w, "read", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(data); err == nil {
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			for {
				done := hostProgressAnswered.Load()
				if seq <= done || hostProgressAnswered.CompareAndSwap(done, seq) {
					break
				}
			}
		}
		return
	case http.MethodPut:
		body, ok := readBody(w, r)
		if !ok {
			return
		}
		raw, err := parseHostToGuest(body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if err := atomicWriteJSON(dest, raw); err != nil {
			http.Error(w, "write", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": hostToGuestJSON})
		return
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleGuestHandoff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	root := s.progressRoot()
	if root == "" {
		http.NotFound(w, r)
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
		return
	}
	event, _ := data["event"].(string)
	if strings.TrimSpace(event) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "handoff payload missing event"})
		return
	}
	line, err := json.Marshal(data)
	if err != nil {
		http.Error(w, "encode", http.StatusInternalServerError)
		return
	}
	dest := filepath.Join(root, guestHandoffJSONL)
	f, err := os.OpenFile(dest, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		http.Error(w, "write", http.StatusInternalServerError)
		return
	}
	_, err = f.Write(append(line, '\n'))
	_ = f.Close()
	if err != nil {
		http.Error(w, "write", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) progressRoot() string {
	if s.roots.ProgressDir == "" {
		return ""
	}
	_ = os.MkdirAll(s.roots.ProgressDir, 0o755)
	return s.roots.ProgressDir
}

func parseProgress(body []byte) (progress.Event, map[string]any, error) {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return progress.Event{}, nil, fmt.Errorf("invalid JSON body")
	}
	ev, err := progress.ParseEvent(body)
	if err != nil {
		return progress.Event{}, nil, fmt.Errorf("progress payload missing required fields (seq, status, …)")
	}
	if err := ev.Validate(); err != nil {
		return progress.Event{}, nil, err
	}
	return ev, raw, nil
}

// parseHostToGuest accepts DeployProgress snapshots or legacy Event payloads.
func parseHostToGuest(body []byte) (map[string]any, error) {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("invalid JSON body")
	}
	if progress.IsDeployProgressJSON(body) {
		dp, err := progress.ParseDeployProgress(body)
		if err != nil {
			return nil, err
		}
		if err := dp.Validate(); err != nil {
			return nil, err
		}
		return raw, nil
	}
	ev, err := progress.ParseEvent(body)
	if err != nil {
		return nil, fmt.Errorf("progress payload missing required fields (seq/status or overall_percent)")
	}
	if err := ev.Validate(); err != nil {
		return nil, err
	}
	return raw, nil
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return nil, false
	}
	return body, true
}

func writeJSON(w http.ResponseWriter, code int, payload map[string]any) {
	body, _ := json.Marshal(payload)
	body = append(body, '\n')
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

func atomicWriteJSON(path string, payload map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func safeResolveUnder(root, relURL string) string {
	rel := strings.TrimPrefix(strings.ReplaceAll(relURL, "\\", "/"), "/")
	parts := strings.Split(rel, "/")
	for _, p := range parts {
		if p == ".." {
			return ""
		}
	}
	if root == "" {
		return ""
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	cand, err := filepath.Abs(filepath.Join(rootAbs, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	sep := string(os.PathSeparator)
	if cand != rootAbs && !strings.HasPrefix(cand, rootAbs+sep) {
		return ""
	}
	return cand
}
