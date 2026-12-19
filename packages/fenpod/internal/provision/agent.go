package provision

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

var peMZ = []byte{'M', 'Z'}

var machoMagics = [][]byte{
	{0xfe, 0xed, 0xfa, 0xce},
	{0xce, 0xfa, 0xed, 0xfe},
	{0xfe, 0xed, 0xfa, 0xcf},
	{0xcf, 0xfa, 0xed, 0xfe},
	{0xca, 0xfe, 0xba, 0xbe},
	{0xbe, 0xba, 0xfe, 0xca},
}

func AssertWindowsPEAgentBinary(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("fenpod-agent binary unreadable: %s: %w", path, err)
	}
	defer f.Close()
	head := make([]byte, 4)
	n, err := io.ReadFull(f, head)
	if err != nil && n == 0 {
		return fmt.Errorf("fenpod-agent binary unreadable: %s: %w", path, err)
	}
	if n >= 2 && head[0] == peMZ[0] && head[1] == peMZ[1] {
		return nil
	}
	kind := "unknown"
	for _, m := range machoMagics {
		if n >= len(m) && string(head[:len(m)]) == string(m) {
			kind = "Mach-O (macOS host binary)"
			break
		}
	}
	return fmt.Errorf(
		"fenpod-agent binary is not a Windows PE executable (%s): %s. Rebuild with GOOS=windows (packages/fenpod-agent/scripts/build.sh) or set FENPOD_AGENT_BINARY to dist/fenpod-agent-windows-arm64.exe / fenpod-agent-windows-amd64.exe. Staging a Darwin binary makes guest :8080 never listen (hostfwd looks like agent=tcp-hang).",
		kind, path,
	)
}

func guestGoarch() string {
	if runtime.GOARCH == "arm64" {
		return "arm64"
	}
	return "amd64"
}

func ResolveFenpodAgentBinary() (string, error) {
	if p := env.AgentBinary(); p != "" {
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			return "", nil
		}
		if err := AssertWindowsPEAgentBinary(p); err != nil {
			return "", err
		}
		return p, nil
	}
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return "", nil
	}
	dist := filepath.Join(root, "packages", "fenpod-agent", "dist", "fenpod-agent-windows-"+guestGoarch()+".exe")
	if st, err := os.Stat(dist); err != nil || st.IsDir() {
		return "", nil
	}
	if err := AssertWindowsPEAgentBinary(dist); err != nil {
		return "", nil
	}
	return dist, nil
}

func EnsureAgentToken(vmDir string) (string, error) {
	if tok := env.AgentToken(); tok != "" {
		return tok, nil
	}
	cache := filepath.Join(vmDir, ".fenpod")
	if err := paths.MkdirAll(cache, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(cache, "agent-token.txt")
	if raw, err := os.ReadFile(path); err == nil {
		tok := strings.TrimSpace(string(raw))
		if tok != "" {
			return tok, nil
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(buf)
	if err := os.WriteFile(path, []byte(tok+"\n"), 0o600); err != nil {
		return "", err
	}
	return tok, nil
}

// WriteAgentToken stores token as the VM's agent token (owner-readable only).
func WriteAgentToken(vmDir, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return fmt.Errorf("empty agent token")
	}
	cache := filepath.Join(vmDir, ".fenpod")
	if err := paths.MkdirAll(cache, 0o755); err != nil {
		return err
	}
	path := filepath.Join(cache, "agent-token.txt")
	// Remove first: WriteFile keeps the mode of an existing file.
	_ = os.Remove(path)
	return os.WriteFile(path, []byte(token+"\n"), 0o600)
}

func defaultAgentConfigJSON() map[string]any {
	base := "http://" + env.ArtifactHTTPGuestHost() + ":" + fmt.Sprintf("%d", env.ArtifactHTTPPort())
	return map[string]any{
		"profile":                "setup",
		"listen":                 "0.0.0.0:8080",
		"workdir":                `C:\ProgramData\FenpodAgent`,
		"tokenFile":              `C:\ProgramData\FenpodAgent\token.txt`,
		"artifactHttpBase":       base,
		"progressUrl":            base + "/fenpod/progress/guest-to-host",
		"rawExecEnabled":         true,
		"scriptExecutionEnabled": false,
		"serviceAccount":         "LocalSystem",
		"privilegeProfile":       "full",
		"serviceName":            "FenpodAgent",
		"defaultTimeoutSeconds":  3600,
		"logLevel":               "debug",
	}
}

func StageFenpodAgent(staging, vmDir, tokenVMDir string) error {
	binary, err := ResolveFenpodAgentBinary()
	if err != nil {
		return err
	}
	if binary == "" {
		if env.AgentRequired() {
			return fmt.Errorf("fenpod-agent.exe not found. Run packages/fenpod-agent/scripts/build.sh or set FENPOD_AGENT_BINARY.")
		}
		return nil
	}
	if err := AssertWindowsPEAgentBinary(binary); err != nil {
		return err
	}
	tokenRoot := vmDir
	if tokenVMDir != "" {
		tokenRoot = tokenVMDir
	}
	token, err := EnsureAgentToken(tokenRoot)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(binary)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(staging, env.AgentExeName()), raw, 0o755); err != nil {
		return err
	}
	cfg, err := json.MarshalIndent(defaultAgentConfigJSON(), "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(staging, "config.json"), append(cfg, '\n'), 0o644); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(staging, "token.txt"))
	return os.WriteFile(filepath.Join(staging, "token.txt"), []byte(token+"\n"), 0o600)
}
