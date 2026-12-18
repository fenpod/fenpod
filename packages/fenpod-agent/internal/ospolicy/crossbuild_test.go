package ospolicy_test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWindowsCrossCompile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("native windows build covered by default test run")
	}
	moduleRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-o", "/dev/null", "./...")
	cmd.Dir = moduleRoot
	cmd.Env = append(cmd.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("GOOS=windows build failed: %v\n%s", err, out)
	}
}
