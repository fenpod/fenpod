//go:build windows

package setup

import (
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Processes that mean setup, servicing, updates or scans are still working.
var quiescenceBusyProcesses = map[string]string{
	"setup.exe":            "windows setup",
	"setuphost.exe":        "windows setup",
	"windeploy.exe":        "windows setup deployment",
	"oobeldr.exe":          "oobe",
	"msoobe.exe":           "oobe",
	"tiworker.exe":         "windows servicing (TiWorker)",
	"trustedinstaller.exe": "windows servicing (TrustedInstaller)",
	"wusa.exe":             "windows update standalone installer",
	"mousocoreworker.exe":  "windows update orchestrator",
	"usoclient.exe":        "windows update orchestrator",
	"dism.exe":             "dism",
	"dismhost.exe":         "dism",
	"mpcmdrun.exe":         "defender scan/update",
	"mscorsvw.exe":         ".net native image generation",
	"ngen.exe":             ".net native image generation",
	"ngentask.exe":         ".net native image generation",
	"msiexec.exe":          "windows installer",
}

// Registry keys whose presence means servicing has work queued for a reboot.
var quiescenceServicingKeys = map[string]string{
	`SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`:    "servicing reboot pending",
	`SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootInProgress`: "servicing reboot in progress",
	`SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\PackagesPending`:  "servicing packages pending",
	`SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired`:   "windows update reboot required",
}

func probeQuiescence() quiescenceSample {
	s := quiescenceSample{setupComplete: windowsSetupComplete(), cpuBusy: cpuBusyPercent(), activityBased: true}
	busy, resident, desktop := busyProcesses()
	s.busy = append(s.busy, busy...)
	s.resident = resident
	s.desktop = desktop
	for path, label := range quiescenceServicingKeys {
		if k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE); err == nil {
			k.Close()
			s.busy = append(s.busy, label)
		}
	}
	if busySuggestsServicing(s.busy) {
		s.detail = probeServicingDetail(s.busy)
	}
	return s
}

func regDWORD(path, name string) (uint64, bool) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	return v, err == nil
}

// windowsSetupComplete reads Windows' own setup state (not Fenpod markers): setup and
// OOBE are no longer in progress and the image state is IMAGE_STATE_COMPLETE.
func windowsSetupComplete() bool {
	if v, ok := regDWORD(`SYSTEM\Setup`, "SystemSetupInProgress"); !ok || v != 0 {
		return false
	}
	// OOBEInProgress is absent on some builds once OOBE finished.
	if v, ok := regDWORD(`SYSTEM\Setup`, "OOBEInProgress"); ok && v != 0 {
		return false
	}
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Setup\State`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return false
	}
	defer k.Close()
	state, _, err := k.GetStringValue("ImageState")
	return err == nil && strings.EqualFold(strings.TrimSpace(state), "IMAGE_STATE_COMPLETE")
}

// hostActivity remembers the CPU and I/O counters of lingering hosts between samples.
// probeQuiescence runs on one goroutine (the sampler), so no lock is needed.
var hostActivity activityTracker

// busyProcesses returns the processes that mean setup, servicing, updates or scans
// are working, the lingering hosts that are loaded but idle, and whether the Windows
// shell runs (a user is signed in at the desktop).
func busyProcesses() (busy, resident []string, desktop bool) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return []string{processListUnavailable}, nil, false
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var procs []procInfo
	var names []string
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		procs = append(procs, procInfo{pid: entry.ProcessID, parent: entry.ParentProcessID})
		names = append(names, strings.ToLower(windows.UTF16ToString(entry.ExeFile[:])))
	}
	// An msiexec with a live child (an EXE custom action, a resumed bundle) is at
	// work even when msiexec itself is idle. Creation times are read only for the
	// msiexec processes and their children.
	msiexecs := map[uint32]bool{}
	for i, p := range procs {
		if names[i] == "msiexec.exe" {
			msiexecs[p.pid] = true
		}
	}
	if len(msiexecs) > 0 {
		for i, p := range procs {
			if msiexecs[p.pid] || msiexecs[p.parent] {
				procs[i].created = processCreated(p.pid)
			}
		}
	}
	hasChild := parentsWithLiveChild(procs, msiexecs)
	installerTxn := false
	if len(msiexecs) > 0 {
		installerTxn = installerTransactionActive(probeMSIExecuteMutex(), probeInstallerInProgressKey())
	}
	seenBusy := map[string]bool{}
	seenResident := map[string]bool{}
	alive := map[uint32]bool{}
	for i, p := range procs {
		name := names[i]
		if name == "explorer.exe" {
			desktop = true
		}
		_, known := quiescenceBusyProcesses[name]
		if known && ambiguousSetupNames[name] && !isWindowsSetupImage(processImagePath(p.pid)) {
			continue
		}
		pid := p.pid
		active := func() bool {
			alive[pid] = true
			usage, measured := processUsage(pid)
			return hostActivity.active(pid, usage, measured)
		}
		switch classifyProcess(name, known, installerTxn, hasChild[pid], active) {
		case verdictBusy:
			seenBusy[name] = true
		case verdictResident:
			seenResident[name] = true
		}
	}
	hostActivity.forget(alive)
	for name := range seenBusy {
		busy = append(busy, quiescenceBusyProcesses[name]+" ("+name+")")
	}
	for name := range seenResident {
		if !seenBusy[name] {
			resident = append(resident, quiescenceBusyProcesses[name]+" ("+name+")")
		}
	}
	sort.Strings(busy)
	sort.Strings(resident)
	return busy, resident, desktop
}

// probeMSIExecuteMutex looks at Global\_MSIExecute, which Windows Installer holds
// for the whole of an install transaction.
//
// A free mutex is taken and given straight back. Ownership of a Windows mutex
// belongs to an OS thread, so the probe runs on a goroutine locked to its own
// thread that is never unlocked: when the goroutine ends, Go ends that thread,
// and Windows frees any mutex the thread still owned (a release that failed
// can never leave the Installer lock held by the agent).
func probeMSIExecuteMutex() probeState {
	result := make(chan probeState, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: see above
		result <- probeMSIExecuteMutexOnThisThread()
	}()
	return <-result
}

func probeMSIExecuteMutexOnThisThread() probeState {
	name, _ := windows.UTF16PtrFromString(`Global\_MSIExecute`)
	h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name)
	if err == windows.ERROR_FILE_NOT_FOUND {
		return probeAbsent
	}
	if err != nil {
		return probeUnknown
	}
	defer windows.CloseHandle(h)
	ev, err := windows.WaitForSingleObject(h, 0)
	switch {
	case err != nil:
		return probeUnknown
	case ev == uint32(windows.WAIT_TIMEOUT):
		return probePresent
	case ev == windows.WAIT_OBJECT_0 || ev == windows.WAIT_ABANDONED:
		// Nobody held it; give it straight back.
		if windows.ReleaseMutex(h) != nil {
			return probeUnknown // the thread ends with the goroutine and frees it
		}
		return probeAbsent
	}
	return probeUnknown
}

// probeInstallerInProgressKey looks at the key Windows Installer creates while a
// transaction runs.
func probeInstallerInProgressKey() probeState {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Installer\InProgress`, registry.QUERY_VALUE)
	if err == nil {
		k.Close()
		return probePresent
	}
	if err == registry.ErrNotExist {
		return probeAbsent
	}
	return probeUnknown
}

// processCreated returns the creation time of a process, or zero when it cannot be read.
func processCreated(pid uint32) time.Time {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return time.Time{}
	}
	defer windows.CloseHandle(h)
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return time.Time{}
	}
	return time.Unix(0, creation.Nanoseconds())
}

// processUsage reads the cumulative CPU time and I/O volume of a process. It works on
// protected processes too (limited query access is enough for both calls).
func processUsage(pid uint32) (procUsage, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return procUsage{}, false
	}
	defer windows.CloseHandle(h)
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return procUsage{}, false
	}
	usage := procUsage{cpu: time.Duration(filetimeTicks(kernel)+filetimeTicks(user)) * 100}
	var io windows.IO_COUNTERS
	if r, _, _ := procGetProcessIoCounters.Call(uintptr(h), uintptr(unsafe.Pointer(&io))); r == 0 {
		return procUsage{}, false
	}
	usage.io = io.ReadTransferCount + io.WriteTransferCount + io.OtherTransferCount
	return usage, true
}

// Many unrelated installers are also called setup.exe (Microsoft Edge's updater among
// them), so these names only count when the image belongs to Windows Setup itself.
var ambiguousSetupNames = map[string]bool{"setup.exe": true, "setuphost.exe": true}

func processImagePath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

var (
	procGetSystemTimes       = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemTimes")
	procGetProcessIoCounters = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessIoCounters")
	cpuMu                    sync.Mutex
	cpuLastIdle              uint64
	cpuLastTotal             uint64
)

func filetimeTicks(ft windows.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

// cpuBusyPercent is system-wide CPU use since the previous call (-1 on the first call).
func cpuBusyPercent() int {
	var idle, kernel, user windows.Filetime
	r, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if r == 0 {
		return -1
	}
	// Kernel time includes idle time.
	idleNow := filetimeTicks(idle)
	totalNow := filetimeTicks(kernel) + filetimeTicks(user)

	cpuMu.Lock()
	defer cpuMu.Unlock()
	prevIdle, prevTotal := cpuLastIdle, cpuLastTotal
	cpuLastIdle, cpuLastTotal = idleNow, totalNow
	if prevTotal == 0 || totalNow <= prevTotal {
		return -1
	}
	total := totalNow - prevTotal
	idleDelta := idleNow - prevIdle
	if idleDelta > total {
		idleDelta = total
	}
	return int((total - idleDelta) * 100 / total)
}
