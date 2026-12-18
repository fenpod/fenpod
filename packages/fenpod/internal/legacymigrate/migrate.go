// Package legacymigrate moves the data of the product's former name
// (~/.winbox and ~/.config/winbox) to the Fenpod locations once.
//
// This is the only place, with its tests, that still names the old
// directories: there are no aliases, no fallbacks and no old env vars.
package legacymigrate

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const legacyName = "winbox"

// Run moves <home>/.winbox to <home>/.fenpod and <config>/winbox to
// <config>/fenpod when the new directory does not exist yet and the old one
// does. config is $XDG_CONFIG_HOME, or <home>/.config when empty. It prints
// one line per move to w. It never overwrites, and it leaves ~/.winbox alone
// while a VM started from it is still running (its qemu.pid is live).
func Run(home, config string, w io.Writer) {
	if home == "" {
		return
	}
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	oldData := filepath.Join(home, "."+legacyName)
	if runningVM(oldData) {
		if !exists(filepath.Join(home, ".fenpod")) && exists(oldData) {
			fmt.Fprintf(w, "fenpod: %s not moved to ~/.fenpod while a VM started from it is running; stop it and run fenpod again\n", oldData)
		}
	} else {
		move(oldData, filepath.Join(home, ".fenpod"), w)
	}
	move(filepath.Join(config, legacyName), filepath.Join(config, "fenpod"), w)
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func move(from, to string, w io.Writer) {
	fi, err := os.Lstat(from)
	if err != nil || !fi.IsDir() || exists(to) {
		return
	}
	if err := os.Rename(from, to); err != nil {
		fmt.Fprintf(w, "fenpod: could not move %s to %s: %v\n", from, to, err)
		return
	}
	fmt.Fprintf(w, "fenpod: moved %s to %s (one-time rename)\n", from, to)
}

// runningVM reports whether any <dir>/qemu/*/qemu.pid names a live process.
func runningVM(dir string) bool {
	pids, _ := filepath.Glob(filepath.Join(dir, "qemu", "*", "qemu.pid"))
	for _, p := range pids {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || pid <= 0 {
			continue
		}
		if alive(pid) {
			return true
		}
	}
	return false
}

func alive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

// init runs the move when the fenpod CLI starts, before any other package
// (such as the Pro licence check) reads ~/.config/fenpod. Test binaries and
// other programs that import this package are left alone.
func init() {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	if name != "fenpod" {
		return
	}
	if home, err := os.UserHomeDir(); err == nil {
		Run(home, os.Getenv("XDG_CONFIG_HOME"), os.Stderr)
	}
}
