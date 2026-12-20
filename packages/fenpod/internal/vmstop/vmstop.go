// Package vmstop turns a VM off the way a person would: it asks Windows to shut
// down and waits for it, and only cuts the power when that does not work.
//
// Killing QEMU is a power cut for the guest: files being written are lost, NTFS is
// left dirty, and after a few such stops Windows boots into Automatic Repair
// instead of the desktop.
package vmstop

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

// DefaultTimeout is how long a clean shutdown may take before Graceful gives up.
//
// Windows lets its update services finish before it powers off, which takes minutes
// when an update is being installed. Graceful returns as soon as the VM is off, so a
// long limit costs nothing in the usual case.
const DefaultTimeout = 10 * time.Minute

// maxNudgeDelay is the longest wait before the power button is pressed as well.
const maxNudgeDelay = time.Minute

// Method says how the guest was asked to shut down.
type Method string

const (
	MethodNotRunning Method = "not-running"
	MethodAgent      Method = "guest-agent"
	MethodACPI       Method = "acpi-power-button"
)

// Result describes a clean shutdown.
type Result struct {
	Method  Method
	Elapsed time.Duration
}

// Options controls Graceful. Zero values give production behaviour.
type Options struct {
	Timeout time.Duration
	// Out receives progress lines (default os.Stderr; io.Discard silences them).
	Out io.Writer

	// Test seams.
	inspect       func(vmName string) (string, qemu.VMState, error)
	agentShutdown func(vmDir string) error
	acpiPowerdown func(vmDir string) error
	poweroffOnOff func(vmDir string) error
	sleep         func(time.Duration)
	now           func() time.Time
}

// ErrTimeout means Windows was still running when the wait ended. The VM has not
// been touched further: the caller decides whether to cut the power.
var ErrTimeout = errors.New("guest did not shut down in time")

// Graceful asks the guest to shut down and waits until QEMU has exited. It prefers
// the guest agent (a full shutdown that closes programs), and presses the ACPI power
// button when the agent cannot be reached or is too old, and again halfway through
// the wait if Windows is still up.
func Graceful(vmName string, opts Options) (Result, error) {
	o := opts.withDefaults()
	started := o.now()
	vmDir, state, err := o.inspect(vmName)
	if err != nil {
		return Result{}, err
	}
	if state != qemu.VMRunning {
		return Result{Method: MethodNotRunning}, nil
	}
	// While installing, QEMU is told to pause on a guest shutdown. Make it exit.
	if err := o.poweroffOnOff(vmDir); err != nil {
		fmt.Fprintf(o.Out, "note: could not set QEMU to exit on guest shutdown (%v); continuing\n", err)
	}

	method := MethodAgent
	if err := o.agentShutdown(vmDir); err != nil {
		method = MethodACPI
		if aerr := o.acpiPowerdown(vmDir); aerr != nil {
			return Result{}, fmt.Errorf("cannot ask the guest to shut down: agent: %v; ACPI power button: %w", err, aerr)
		}
	}
	deadline := started.Add(o.Timeout)
	nudged := method == MethodACPI
	for o.now().Before(deadline) {
		_, st, ierr := o.inspect(vmName)
		if ierr == nil && st != qemu.VMRunning {
			return Result{Method: method, Elapsed: o.now().Sub(started)}, nil
		}
		// Halfway, or after a minute: the agent took the request but Windows is still up. The power
		// button is harmless if a shutdown is already under way.
		if !nudged && o.now().Sub(started) >= min(o.Timeout/2, maxNudgeDelay) {
			nudged = true
			_ = o.acpiPowerdown(vmDir)
		}
		o.sleep(500 * time.Millisecond)
	}
	return Result{Method: method, Elapsed: o.now().Sub(started)}, ErrTimeout
}

func (o Options) withDefaults() Options {
	if o.Timeout <= 0 {
		o.Timeout = DefaultTimeout
	}
	if o.Out == nil {
		o.Out = os.Stderr
	}
	if o.inspect == nil {
		o.inspect = qemu.InspectVM
	}
	if o.agentShutdown == nil {
		o.agentShutdown = func(vmDir string) error {
			c, err := agent.ClientForVMDir(vmDir)
			if err != nil {
				return err
			}
			if !c.Health(3 * time.Second) {
				return fmt.Errorf("guest agent not reachable")
			}
			return c.RequestShutdown("host-stop-vm", 2, 15*time.Second)
		}
	}
	if o.acpiPowerdown == nil {
		o.acpiPowerdown = func(vmDir string) error {
			res := qmp.Execute(qemu.CommandSocketPath(vmDir), "system_powerdown", nil, 10*time.Second)
			if !res.OK {
				return fmt.Errorf("qmp system_powerdown: %s", res.Error)
			}
			return nil
		}
	}
	if o.poweroffOnOff == nil {
		o.poweroffOnOff = qemu.RestoreNormalRebootAction
	}
	if o.sleep == nil {
		o.sleep = time.Sleep
	}
	if o.now == nil {
		o.now = time.Now
	}
	return o
}
