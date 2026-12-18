package qemu

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const firmwareSerialMaxBytes = 4 << 20

// FirmwareSerialLogPath captures the EDK2 / Windows boot manager serial console
// ("BdsDxe: loading Boot0001", "failed to load ... Not Found"), which explains UEFI
// boot stalls that a screenshot only shows as "Start boot option".
func FirmwareSerialLogPath(vmDir string) string {
	return filepath.Join(vmDir, "firmware-serial.log")
}

func firmwareSerialArgs(vmDir string) []string {
	return []string{
		"-chardev", fmt.Sprintf("file,id=fenpodserial,path=%s,append=on", FirmwareSerialLogPath(vmDir)),
		"-serial", "chardev:fenpodserial",
	}
}

// rotateFirmwareSerialLog keeps one previous log so an append-mode file stays bounded.
func rotateFirmwareSerialLog(vmDir string) {
	path := FirmwareSerialLogPath(vmDir)
	if st, err := os.Stat(path); err == nil && st.Size() > firmwareSerialMaxBytes {
		_ = os.Rename(path, path+".1")
	}
}

// FirmwareSerialTail returns the last maxLines non-empty lines of the firmware serial log.
func FirmwareSerialTail(vmDir string, maxLines int) []string {
	raw, err := os.ReadFile(FirmwareSerialLogPath(vmDir))
	if err != nil {
		return nil
	}
	const maxRead = 64 << 10
	if len(raw) > maxRead {
		raw = raw[len(raw)-maxRead:]
	}
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(string(raw), "\r", "\n"), "\n") {
		if l = strings.TrimSpace(stripANSI(l)); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines
}

// stripANSI drops terminal escape sequences EDK2 emits on its serial console.
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b {
			i++
			if i < len(s) && s[i] == '[' {
				for i+1 < len(s) && (s[i+1] < 0x40 || s[i+1] > 0x7e) {
					i++
				}
				i++
			}
			continue
		}
		if s[i] < 0x20 && s[i] != '\t' {
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
