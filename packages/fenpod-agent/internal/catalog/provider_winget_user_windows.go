//go:build windows

package catalog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/consolesession"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

// wingetInstallPerUser installs a package that only ships a per-user installer.
//
// The agent runs as the service account. A per-user installer run that way lands
// in the service profile, where nobody can use the program, and some of them never
// return. So the install runs as the user signed in at the guest console, with
// that user's own winget.
func wingetInstallPerUser(ctx context.Context, pkg string, args []string, log func(string), progress func(string, string)) (int, error) {
	fail := int(WingetNoApplicableInstaller)
	user, err := consolesession.CurrentUser()
	if err != nil {
		if errors.Is(err, consolesession.ErrNoConsole) {
			return fail, errors.New(perUserNoConsoleMessage(pkg))
		}
		return fail, fmt.Errorf("%s only has a per-user installer, and the signed-in user could not be determined: %w", pkg, err)
	}
	exe := userWingetPath(user.ProfileDir)
	if _, statErr := os.Lstat(exe); statErr != nil {
		return fail, errors.New(perUserNoWingetMessage(pkg, user.Name, exe))
	}
	out, err := perUserOutputFile(pkg)
	if err != nil {
		return fail, fmt.Errorf("%s: per-user install log: %w", pkg, err)
	}
	defer os.Remove(out)
	// Same direct downloader for the user's own winget (the user's choice wins).
	if value, manage := wingetDownloaderChoice(os.Getenv("FENPOD_WINGET_DOWNLOADER")); manage {
		if _, err := applyWingetDownloader(userWingetSettingsPath(user.ProfileDir), value, false); err != nil {
			log("winget: could not set the downloader for " + user.Name + ": " + err.Error())
		}
	}

	log(fmt.Sprintf("winget: installing %s for the signed-in user %s", pkg, user.Name))
	progress("running", fmt.Sprintf("winget install %s (for user %s)", pkg, user.Name))
	log(exe + " " + strings.Join(args, " "))
	observability.Default().SetWaitingOn(exe + " " + strings.Join(args, " "))
	defer observability.Default().ClearWaitingOn()
	code, runErr := consolesession.RunAsUser(ctx, exe, args, out)
	if raw, readErr := os.ReadFile(out); readErr == nil {
		for _, line := range wingetOutputLines(string(raw), perUserLogLines) {
			log("winget (" + user.Name + "): " + line)
		}
	}
	return code, runErr
}

// perUserOutputFile is where the user's winget writes its output. The agent opens
// the file and hands it to the process, so the user needs no rights on the folder.
func perUserOutputFile(pkg string) (string, error) {
	dir := filepath.Join(paths.ProgramDataAgent, "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "winget-user-"+safeFileToken(pkg)+".log"), nil
}
