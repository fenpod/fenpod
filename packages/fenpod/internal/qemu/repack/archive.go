package repack

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

func isoArchiveListsPath(listing, relPath string) bool {
	rel := strings.ReplaceAll(relPath, "\\", "/")
	rel = strings.Trim(rel, "/")
	for _, line := range strings.Split(listing, "\n") {
		entry := strings.TrimSpace(line)
		entry = strings.TrimPrefix(entry, "./")
		entry = strings.ReplaceAll(entry, "\\", "/")
		if entry == rel || strings.HasSuffix(entry, "/"+rel) {
			return true
		}
	}
	return false
}

func captureStdout(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("%s", detail)
	}
	return stdout.String(), nil
}
