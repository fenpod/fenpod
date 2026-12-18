package qemu

import (
	"os"
	"strings"
	"testing"
)

func TestFirmwareSerialTailStripsEscapesAndKeepsLast(t *testing.T) {
	dir := t.TempDir()
	body := "\x1b[2J\x1b[01;01HBdsDxe: loading Boot0001 \"UEFI Misc Device\"\r\n" +
		"BdsDxe: starting Boot0001\r\n\r\n" +
		"BdsDxe: failed to load Boot0002 \"UEFI QEMU USB\": Not Found\r\n"
	if err := os.WriteFile(FirmwareSerialLogPath(dir), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := FirmwareSerialTail(dir, 2)
	want := []string{"BdsDxe: starting Boot0001", "BdsDxe: failed to load Boot0002 \"UEFI QEMU USB\": Not Found"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q want %q", got, want)
	}
	if FirmwareSerialTail(t.TempDir(), 5) != nil {
		t.Fatal("missing log must return nil")
	}
}

func TestRotateFirmwareSerialLogBounded(t *testing.T) {
	dir := t.TempDir()
	path := FirmwareSerialLogPath(dir)
	if err := os.WriteFile(path, make([]byte, firmwareSerialMaxBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	rotateFirmwareSerialLog(dir)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("oversized log must rotate: %v", err)
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatal(err)
	}
}
