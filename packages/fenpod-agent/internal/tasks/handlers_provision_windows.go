//go:build windows

package tasks

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"golang.org/x/sys/windows/registry"
)

func runGuestProvisionCheck() (provisionCheckResult, error) {
	checks := []provisionCheck{}
	ok := true

	uacOK := checkUAC()
	checks = append(checks, provisionCheck{Name: "UAC never notify for admins", OK: uacOK})
	if !uacOK {
		ok = false
	}

	vcX86 := fileExists(filepath.Join(os.Getenv("WINDIR"), "SysWOW64", "vcruntime140.dll"))
	checks = append(checks, provisionCheck{Name: "VC++ x86", OK: vcX86})
	if !vcX86 {
		ok = false
	}
	vcX64 := fileExists(filepath.Join(os.Getenv("WINDIR"), "System32", "vcruntime140.dll"))
	checks = append(checks, provisionCheck{Name: "VC++ x64", OK: vcX64})
	if !vcX64 {
		ok = false
	}

	aceOK := checkACE()
	if aceOK {
		checks = append(checks, provisionCheck{Name: "32-bit ACE", OK: true})
	} else {
		checks = append(checks, provisionCheck{Name: "32-bit ACE", OK: false, Warning: true, Detail: "not installed"})
	}

	setupLogs := []string{paths.SetupCompleteLog, filepath.Join(paths.LegacyFenpodRoot, "logs", "setupcomplete.log")}
	setupOK, hit := checkSetupComplete(setupLogs)
	checks = append(checks, provisionCheck{Name: "SetupComplete log (" + hit + ")", OK: setupOK})
	if !setupOK {
		ok = false
	}

	initialLog := paths.LegacyCatalogInitialLog
	outcome := catalog.PlanLogOutcomeFromFile(initialLog)
	switch outcome.Status {
	case "ok":
		checks = append(checks, provisionCheck{Name: "Initial catalog plan log", OK: true, Detail: outcome.Detail})
	case "missing":
		if vcX86 && vcX64 {
			checks = append(checks, provisionCheck{Name: "Initial catalog plan log", OK: false, Warning: true, Detail: outcome.Detail})
		} else {
			checks = append(checks, provisionCheck{Name: "Initial catalog plan log", OK: false, Detail: outcome.Detail})
			ok = false
		}
	case "deferred":
		checks = append(checks, provisionCheck{Name: "Initial catalog plan log", OK: false, Warning: true, Detail: outcome.Detail})
	default:
		if vcX86 && vcX64 {
			checks = append(checks, provisionCheck{Name: "Initial catalog plan log", OK: false, Warning: true, Detail: outcome.Detail})
		} else {
			checks = append(checks, provisionCheck{Name: "Initial catalog plan log", OK: false, Detail: outcome.Detail})
			ok = false
		}
	}

	return provisionCheckResult{OK: ok, Checks: checks}, nil
}

func checkUAC() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	consent, _, err := k.GetIntegerValue("ConsentPromptBehaviorAdmin")
	if err != nil {
		return false
	}
	secure, _, err := k.GetIntegerValue("PromptOnSecureDesktop")
	if err != nil {
		return false
	}
	return consent == 0 && secure == 0
}

func checkACE() bool {
	paths := []string{
		`SOFTWARE\WOW6432Node\Classes\Microsoft.ACE.OLEDB.16.0`,
		`SOFTWARE\WOW6432Node\Classes\Microsoft.ACE.OLEDB.12.0`,
	}
	for _, p := range paths {
		if k, err := registry.OpenKey(registry.LOCAL_MACHINE, p, registry.QUERY_VALUE); err == nil {
			k.Close()
			return true
		}
	}
	cp := os.Getenv("CommonProgramFiles(x86)")
	if cp != "" {
		dll := filepath.Join(cp, "Microsoft Shared", "OFFICE16", "ACEODBC.DLL")
		if fileExists(dll) {
			return true
		}
	}
	return false
}

func checkSetupComplete(logs []string) (bool, string) {
	for _, p := range logs {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if strings.Contains(string(raw), paths.SetupCompleteOK) {
			return true, p
		}
	}
	if len(logs) > 0 {
		return false, logs[0]
	}
	return false, ""
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
