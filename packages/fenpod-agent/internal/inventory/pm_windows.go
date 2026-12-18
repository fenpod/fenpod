//go:build windows

package inventory

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
)

var regexpSplit2Plus = regexp.MustCompile(`\s{2,}`)

func wingetPackages(ctx context.Context) []map[string]string {
	if _, err := exec.LookPath("winget.exe"); err != nil {
		return nil
	}
	out, err := exec.CommandContext(ctx, "winget.exe", "list", "--accept-source-agreements", "--disable-interactivity").CombinedOutput()
	if err != nil {
		return nil
	}
	var rows []map[string]string
	lines := strings.Split(string(out), "\n")
	for i := 2; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "-") {
			continue
		}
		parts := splitColumns(line, 3)
		if len(parts) == 0 || parts[0] == "" {
			continue
		}
		row := map[string]string{"id": parts[0], "source": "winget"}
		if len(parts) > 1 {
			row["version"] = parts[1]
		}
		if len(parts) > 2 {
			row["name"] = parts[2]
		}
		rows = append(rows, row)
	}
	return rows
}

func chocoPackages(ctx context.Context) []map[string]string {
	if _, err := exec.LookPath("choco.exe"); err != nil {
		return nil
	}
	out, err := exec.CommandContext(ctx, "choco.exe", "list", "--local-only", "-r").CombinedOutput()
	if err != nil {
		return nil
	}
	var rows []map[string]string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 2)
		if len(parts) != 2 {
			continue
		}
		rows = append(rows, map[string]string{
			"id": parts[0], "version": parts[1], "name": parts[0], "source": "chocolatey",
		})
	}
	return rows
}

func splitColumns(line string, max int) []string {
	fields := strings.Fields(line)
	if len(fields) <= max {
		return fields
	}
	// winget uses wide spacing; fall back to regex split on 2+ spaces
	parts := regexpSplit2Plus.Split(line, -1)
	if len(parts) > max {
		return parts[:max]
	}
	return parts
}
