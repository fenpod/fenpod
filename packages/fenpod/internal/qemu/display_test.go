package qemu

import (
	"runtime"
	"strings"
	"testing"
)

func TestDisplayArgvDarwinZoomDefault(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin display defaults")
	}
	t.Setenv("FENPOD_QEMU_DISPLAY", "")
	t.Setenv("FENPOD_QEMU_ZOOM", "")
	argv := DisplayArgv()
	if !argvHasPair(argv, "-display", "cocoa,zoom-to-fit=on") {
		t.Fatalf("default zoom=2 want cocoa,zoom-to-fit=on, got %v", argv)
	}
	if zoomFactor() != 2 {
		t.Fatalf("factor=%d", zoomFactor())
	}
	if !displayIsGraphical() {
		t.Fatal("default must be graphical")
	}
	if qemuUsesDaemonize() {
		t.Fatal("graphical must not daemonize")
	}
}

func TestDisplayArgvLinuxGUIZoomDefault(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux display defaults")
	}
	t.Setenv("FENPOD_QEMU_DISPLAY", "")
	t.Setenv("FENPOD_QEMU_ZOOM", "")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("WAYLAND_DISPLAY", "")
	argv := DisplayArgv()
	if !argvHasPair(argv, "-display", "gtk,zoom-to-fit=on") {
		t.Fatalf("linux GUI default want gtk,zoom-to-fit=on, got %v", argv)
	}
	if zoomFactor() != 2 {
		t.Fatalf("factor=%d", zoomFactor())
	}
	if qemuUsesDaemonize() {
		t.Fatal("linux GUI zoom must not daemonize")
	}
}

func TestDisplayArgvLinuxHeadlessDefault(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux headless defaults")
	}
	t.Setenv("FENPOD_QEMU_DISPLAY", "")
	t.Setenv("FENPOD_QEMU_ZOOM", "")
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	argv := DisplayArgv()
	// Explicit none keeps QEMU from probing GTK on ssh/CI hosts.
	if !argvHasPair(argv, "-display", "none") && len(argv) != 0 {
		t.Fatalf("headless linux want -display none or omit, got %v", argv)
	}
	if displayIsGraphical() {
		t.Fatal("headless must not be graphical")
	}
	if !qemuUsesDaemonize() {
		t.Fatal("headless linux should daemonize")
	}
}

func TestDisplayArgvZoomModes(t *testing.T) {
	t.Setenv("FENPOD_QEMU_DISPLAY", "")
	backend := displayBackend()
	if backend == "" {
		t.Skip("no display backend on this GOOS")
	}
	if runtime.GOOS == "linux" {
		t.Setenv("DISPLAY", ":0")
	}
	cases := []struct {
		zoom string
		want string
		fac  int
	}{
		{"1", backend, 0},
		{"fit", backend + ",zoom-to-fit=on", 0},
		{"3", backend + ",zoom-to-fit=on", 3},
		{"off", "none", 0},
		{"none", "none", 0},
	}
	for _, tc := range cases {
		t.Setenv("FENPOD_QEMU_ZOOM", tc.zoom)
		argv := DisplayArgv()
		if !argvHasPair(argv, "-display", tc.want) {
			t.Fatalf("zoom=%s: want %q in %v", tc.zoom, tc.want, argv)
		}
		if zoomFactor() != tc.fac {
			t.Fatalf("zoom=%s: factor=%d want %d", tc.zoom, zoomFactor(), tc.fac)
		}
	}
}

func TestDisplayArgvOverride(t *testing.T) {
	t.Setenv("FENPOD_QEMU_ZOOM", "2")
	t.Setenv("FENPOD_QEMU_DISPLAY", "gtk,full-screen=on")
	if runtime.GOOS == "linux" {
		t.Setenv("DISPLAY", "") // override must win even without DISPLAY
	}
	argv := DisplayArgv()
	if !argvHasPair(argv, "-display", "gtk,full-screen=on") {
		t.Fatalf("%v", argv)
	}
	joined := strings.Join(argv, " ")
	if strings.Contains(joined, "zoom-to-fit") {
		t.Fatalf("override must win: %v", argv)
	}
	if !displayIsGraphical() {
		t.Fatal("override gtk is graphical")
	}
}

func TestParseZoomMode(t *testing.T) {
	cases := []struct {
		in   string
		kind zoomKind
		fac  int
	}{
		{"2", zoomScale, 2},
		{"2x", zoomScale, 2},
		{"1", zoomOneToOne, 0},
		{"fit", zoomFit, 0},
		{"off", zoomNone, 0},
	}
	for _, tc := range cases {
		m := parseZoomMode(tc.in)
		if m.kind != tc.kind || (tc.kind == zoomScale && m.factor != tc.fac) {
			t.Fatalf("%q → kind=%d fac=%d want kind=%d fac=%d", tc.in, m.kind, m.factor, tc.kind, tc.fac)
		}
	}
}
