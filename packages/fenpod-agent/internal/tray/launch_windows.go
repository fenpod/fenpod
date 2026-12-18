//go:build windows

package tray

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const noActiveSession = 0xFFFFFFFF

// ExeName is the tray's own image. The tray runs from a copy of the agent binary so that
// a running tray never locks fenpod-agent.exe against an upgrade, and so that it can be
// told apart from agent CLI invocations in the user's session.
const ExeName = "fenpod-agent-tray.exe"

// EnsureRunningInActiveSession starts the tray in the interactive console session if it
// is not already running there. Called from the agent service (LocalSystem), which may
// create processes in a user's session; reports whether it started one. agentExe is the
// service binary, port the agent's HTTP port on this machine.
func EnsureRunningInActiveSession(agentExe, port string) (started bool, err error) {
	exePath := filepath.Join(filepath.Dir(agentExe), ExeName)
	session := windows.WTSGetActiveConsoleSessionId()
	if session == noActiveSession || session == 0 {
		return false, nil // nobody at the console (services live in session 0)
	}
	if trayRunningInSession(exePath, session) {
		return false, nil
	}

	var userToken windows.Token
	if err := windows.WTSQueryUserToken(session, &userToken); err != nil {
		// No user logged on in that session yet (logon screen): not an error.
		return false, nil
	}
	defer userToken.Close()

	if err := syncBinary(agentExe, exePath); err != nil {
		return false, fmt.Errorf("stage tray binary: %w", err)
	}

	var env *uint16
	if err := windows.CreateEnvironmentBlock(&env, userToken, false); err != nil {
		return false, fmt.Errorf("environment block: %w", err)
	}
	defer windows.DestroyEnvironmentBlock(env)

	cmdLine, _ := windows.UTF16PtrFromString(`"` + exePath + `" tray --port ` + port + ` --watch "` + agentExe + `"`)
	desktop, _ := windows.UTF16PtrFromString(`winsta0\default`)
	workDir, _ := windows.UTF16PtrFromString(filepath.Dir(exePath))
	si := windows.StartupInfo{Desktop: desktop}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	// CREATE_NO_WINDOW: the agent is a console program and must not flash a console.
	flags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NO_WINDOW)
	if err := windows.CreateProcessAsUser(userToken, nil, cmdLine, nil, nil, false, flags, env, workDir, &si, &pi); err != nil {
		return false, fmt.Errorf("start tray in session %d: %w", session, err)
	}
	windows.CloseHandle(pi.Thread)
	windows.CloseHandle(pi.Process)
	return true, nil
}

// syncBinary makes dst a copy of src unless it already is one (same size and mtime).
// A tray of the previous version exits by itself when src changes (see Options.WatchPath),
// so a locked dst only means "try again on the next round".
func syncBinary(src, dst string) error {
	si, err := os.Stat(src)
	if err != nil {
		return err
	}
	if di, err := os.Stat(dst); err == nil && di.Size() == si.Size() && di.ModTime().Equal(si.ModTime()) {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chtimes(tmp, si.ModTime(), si.ModTime()); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// trayRunningInSession looks for a tray process in the session.
func trayRunningInSession(exePath string, session uint32) bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	want := strings.ToLower(filepath.Base(exePath))
	self := uint32(os.Getpid())
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		if entry.ProcessID == self || strings.ToLower(windows.UTF16ToString(entry.ExeFile[:])) != want {
			continue
		}
		var sid uint32
		if windows.ProcessIdToSessionId(entry.ProcessID, &sid) == nil && sid == session {
			return true
		}
	}
	return false
}
