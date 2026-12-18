//go:build windows

package consolesession

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/installerlog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/proctree"
	"golang.org/x/sys/windows"
)

const (
	noActiveSession = 0xFFFFFFFF
	waitTimeout     = 0x00000102
	waitSlice       = 500
)

// Available reports whether a user is logged on at the console.
func Available() bool {
	session := windows.WTSGetActiveConsoleSessionId()
	return session != 0 && session != noActiveSession
}

// Run starts exe on the console desktop as the service account (SYSTEM when the
// agent service calls it) and waits until it exits or ctx is cancelled.
func Run(ctx context.Context, exe string, args []string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 1, err
	}
	session := windows.WTSGetActiveConsoleSessionId()
	if session == 0 || session == noActiveSession {
		return 1, ErrNoConsole
	}
	if err := enableLaunchPrivileges(); err != nil {
		return 1, fmt.Errorf("%w: %v", ErrLaunch, err)
	}
	// DuplicateTokenEx needs TOKEN_DUPLICATE on the source handle.
	var procToken windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY, &procToken); err != nil {
		return 1, fmt.Errorf("%w: open process token: %v", ErrLaunch, err)
	}
	defer procToken.Close()

	var userToken windows.Token
	if err := windows.DuplicateTokenEx(procToken, windows.MAXIMUM_ALLOWED, nil, windows.SecurityImpersonation, windows.TokenPrimary, &userToken); err != nil {
		return 1, fmt.Errorf("%w: duplicate token: %v", ErrLaunch, err)
	}
	defer userToken.Close()
	if err := windows.SetTokenInformation(userToken, windows.TokenSessionId, (*byte)(unsafe.Pointer(&session)), uint32(unsafe.Sizeof(session))); err != nil {
		return 1, fmt.Errorf("%w: set session %d: %v", ErrLaunch, session, err)
	}

	var env *uint16
	if err := windows.CreateEnvironmentBlock(&env, userToken, false); err != nil {
		return 1, fmt.Errorf("%w: environment block: %v", ErrLaunch, err)
	}
	defer windows.DestroyEnvironmentBlock(env)

	if again := windows.WTSGetActiveConsoleSessionId(); again != session {
		if again == 0 || again == noActiveSession {
			return 1, ErrNoConsole
		}
		session = again
		if err := windows.SetTokenInformation(userToken, windows.TokenSessionId, (*byte)(unsafe.Pointer(&session)), uint32(unsafe.Sizeof(session))); err != nil {
			return 1, fmt.Errorf("%w: set session %d: %v", ErrLaunch, session, err)
		}
	}
	desktop, _ := windows.UTF16PtrFromString(`winsta0\default`)
	workDir, _ := windows.UTF16PtrFromString(filepath.Dir(exe))
	si := windows.StartupInfo{Desktop: desktop}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	flags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_BREAKAWAY_FROM_JOB)
	err := createProcess(userToken, exe, args, flags, env, workDir, &si, &pi)
	if err != nil {
		// A service job that forbids breakaway still accepts the process in-job.
		flags &^= windows.CREATE_BREAKAWAY_FROM_JOB
		if err2 := createProcess(userToken, exe, args, flags, env, workDir, &si, &pi); err2 != nil {
			return 1, fmt.Errorf("%w: start in session %d: %v (breakaway: %v)", ErrLaunch, session, err2, err)
		}
	}
	defer windows.CloseHandle(pi.Thread)
	defer windows.CloseHandle(pi.Process)

	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	installerlog.Watch(watchCtx)
	return waitProcess(ctx, pi.Process, pi.ProcessId)
}

func createProcess(token windows.Token, exe string, args []string, flags uint32, env *uint16, workDir *uint16, si *windows.StartupInfo, pi *windows.ProcessInformation) error {
	cmd, err := windows.UTF16FromString(commandLine(exe, args))
	if err != nil {
		return err
	}
	return windows.CreateProcessAsUser(token, nil, &cmd[0], nil, nil, false, flags, env, workDir, si, pi)
}

// waitProcess waits for process. When ctx is cancelled it ends the process and
// everything it started (pid), so a timed-out installer leaves nothing behind.
func waitProcess(ctx context.Context, process windows.Handle, pid uint32) (int, error) {
	notedSessionEnd := false
	for {
		if err := ctx.Err(); err != nil {
			_ = proctree.Kill(int(pid))
			_ = windows.TerminateProcess(process, 1)
			_, _ = windows.WaitForSingleObject(process, 5000)
			return 1, err
		}
		if !notedSessionEnd && !Available() {
			notedSessionEnd = true
			fmt.Fprintf(os.Stderr, "WARN: console session ended while the installer is still running; waiting on the process\n")
		}
		ev, err := windows.WaitForSingleObject(process, waitSlice)
		if ev == windows.WAIT_OBJECT_0 {
			var code uint32
			if err := windows.GetExitCodeProcess(process, &code); err != nil {
				return 1, err
			}
			if code == 0 {
				return 0, nil
			}
			return int(code), fmt.Errorf("%s", formatExit(code))
		}
		if ev != waitTimeout && err != nil {
			return 1, err
		}
	}
}

func enableLaunchPrivileges() error {
	// Enabling a privilege needs TOKEN_ADJUST_PRIVILEGES; a query-only handle is
	// refused with "Access is denied".
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	for _, name := range []string{"SeTcbPrivilege", "SeAssignPrimaryTokenPrivilege", "SeIncreaseQuotaPrivilege"} {
		if err := enablePrivilege(token, name); err != nil {
			return err
		}
	}
	return nil
}

func enablePrivilege(token windows.Token, name string) error {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, n, &luid); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	if err := adjustTokenPrivileges(token, &tp); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// adjustTokenPrivileges reports ERROR_NOT_ALL_ASSIGNED. The stock wrapper treats
// that as success because AdjustTokenPrivileges returns TRUE while setting it.
func adjustTokenPrivileges(token windows.Token, tp *windows.Tokenprivileges) error {
	proc := windows.NewLazySystemDLL("advapi32.dll").NewProc("AdjustTokenPrivileges")
	r1, _, err := proc.Call(uintptr(token), 0, uintptr(unsafe.Pointer(tp)), 0, 0, 0)
	if r1 == 0 {
		if err != nil {
			return err
		}
		return windows.ERROR_INVALID_PARAMETER
	}
	if err == windows.ERROR_NOT_ALL_ASSIGNED {
		return err
	}
	return nil
}
