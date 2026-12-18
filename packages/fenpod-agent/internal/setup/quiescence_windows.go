//go:build windows

package setup

import (
	"strings"
	"sync"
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
	s := quiescenceSample{setupComplete: windowsSetupComplete(), cpuBusy: cpuBusyPercent()}
	s.busy = append(s.busy, busyProcesses()...)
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

func busyProcesses() []string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return []string{"process list unavailable"}
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	seen := map[string]bool{}
	var out []string
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		name := strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))
		label, ok := quiescenceBusyProcesses[name]
		if !ok || seen[name] {
			continue
		}
		if ambiguousSetupNames[name] && !isWindowsSetupImage(processImagePath(entry.ProcessID)) {
			continue
		}
		seen[name] = true
		out = append(out, label+" ("+name+")")
	}
	return out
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
	procGetSystemTimes = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemTimes")
	cpuMu              sync.Mutex
	cpuLastIdle        uint64
	cpuLastTotal       uint64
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
