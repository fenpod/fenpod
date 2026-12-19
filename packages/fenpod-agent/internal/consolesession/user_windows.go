//go:build windows

package consolesession

import (
	"context"
	"fmt"
	"syscall"
	"unsafe"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/installerlog"
	"golang.org/x/sys/windows"
)

// CurrentUser reports who is signed in at the console. It returns ErrNoConsole when
// nobody is (no session, or the sign-in screen).
func CurrentUser() (User, error) {
	token, _, err := consoleUserToken()
	if err != nil {
		return User{}, err
	}
	defer token.Close()
	return userFromToken(token)
}

// RunAsUser starts exe as the user signed in at the console, with that user's token,
// profile and environment, and waits until it exits or ctx is cancelled. When
// outputPath is set, the process's stdout and stderr are written to that file.
//
// Run (above) keeps the service account and only borrows the desktop. RunAsUser is
// for work that belongs to the person: a per-user installer run as the service
// account lands in the service profile, where nobody can use it.
func RunAsUser(ctx context.Context, exe string, args []string, outputPath string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 1, err
	}
	token, session, err := consoleUserToken()
	if err != nil {
		return 1, err
	}
	defer token.Close()

	var env *uint16
	if err := windows.CreateEnvironmentBlock(&env, token, false); err != nil {
		return 1, fmt.Errorf("%w: environment block: %v", ErrLaunch, err)
	}
	defer windows.DestroyEnvironmentBlock(env)

	var workDir *uint16
	if profile, err := token.GetUserProfileDirectory(); err == nil && profile != "" {
		workDir, _ = windows.UTF16PtrFromString(profile)
	}
	desktop, _ := windows.UTF16PtrFromString(`winsta0\default`)
	si := windows.StartupInfo{Desktop: desktop}
	si.Cb = uint32(unsafe.Sizeof(si))
	flags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW)
	cmdLine, err := windows.UTF16FromString(commandLine(exe, args))
	if err != nil {
		return 1, fmt.Errorf("%w: command line: %v", ErrLaunch, err)
	}

	// The child inherits its output handles. They are created and handed over under
	// ForkLock, the lock os/exec holds while it starts a process, so neither side
	// leaks a handle into the other's child.
	var pi windows.ProcessInformation
	syscall.ForkLock.Lock()
	inherit := false
	var out, nul windows.Handle
	if outputPath != "" {
		out, nul, err = inheritableOutput(outputPath)
		if err == nil {
			si.Flags |= windows.STARTF_USESTDHANDLES
			si.StdInput, si.StdOutput, si.StdErr = nul, out, out
			inherit = true
		}
	}
	if err == nil {
		err = windows.CreateProcessAsUser(token, nil, &cmdLine[0], nil, nil, inherit, flags, env, workDir, &si, &pi)
	}
	if out != 0 {
		_ = windows.CloseHandle(out)
	}
	if nul != 0 {
		_ = windows.CloseHandle(nul)
	}
	syscall.ForkLock.Unlock()
	if err != nil {
		return 1, fmt.Errorf("%w: start as the console user (session %d): %v", ErrLaunch, session, err)
	}
	defer windows.CloseHandle(pi.Thread)
	defer windows.CloseHandle(pi.Process)

	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	installerlog.Watch(watchCtx)
	return waitProcess(ctx, pi.Process, pi.ProcessId)
}

// consoleUserToken returns a primary token of the user signed in at the console.
func consoleUserToken() (windows.Token, uint32, error) {
	session := windows.WTSGetActiveConsoleSessionId()
	if session == 0 || session == noActiveSession {
		return 0, 0, ErrNoConsole
	}
	if err := enableLaunchPrivileges(); err != nil {
		return 0, 0, fmt.Errorf("%w: %v", ErrLaunch, err)
	}
	var queried windows.Token
	if err := windows.WTSQueryUserToken(session, &queried); err != nil {
		if err == windows.ERROR_NO_TOKEN {
			return 0, 0, ErrNoConsole
		}
		return 0, 0, fmt.Errorf("%w: user token of session %d: %v", ErrLaunch, session, err)
	}
	defer queried.Close()
	var primary windows.Token
	if err := windows.DuplicateTokenEx(queried, windows.MAXIMUM_ALLOWED, nil, windows.SecurityIdentification, windows.TokenPrimary, &primary); err != nil {
		return 0, 0, fmt.Errorf("%w: duplicate user token: %v", ErrLaunch, err)
	}
	return primary, session, nil
}

func userFromToken(token windows.Token) (User, error) {
	tu, err := token.GetTokenUser()
	if err != nil {
		return User{}, fmt.Errorf("%w: token user: %v", ErrLaunch, err)
	}
	account, domain, _, err := tu.User.Sid.LookupAccount("")
	if err != nil {
		return User{}, fmt.Errorf("%w: account name: %v", ErrLaunch, err)
	}
	profile, err := token.GetUserProfileDirectory()
	if err != nil {
		return User{}, fmt.Errorf("%w: profile directory of %s: %v", ErrLaunch, account, err)
	}
	return User{Name: account, Domain: domain, ProfileDir: profile}, nil
}

// inheritableOutput opens path for the child's stdout and stderr, and NUL for its
// stdin, as handles a child process inherits.
func inheritableOutput(path string) (out, nul windows.Handle, err error) {
	sa := windows.SecurityAttributes{InheritHandle: 1}
	sa.Length = uint32(unsafe.Sizeof(sa))
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	out, err = windows.CreateFile(p, windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, &sa, windows.CREATE_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return 0, 0, fmt.Errorf("output file %s: %v", path, err)
	}
	n, _ := windows.UTF16PtrFromString("NUL")
	nul, err = windows.CreateFile(n, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, &sa, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		_ = windows.CloseHandle(out)
		return 0, 0, fmt.Errorf("NUL device: %v", err)
	}
	return out, nul, nil
}
