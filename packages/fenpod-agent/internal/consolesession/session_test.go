package consolesession

import "testing"

func TestFormatExitIncludesFailFastHRESULT(t *testing.T) {
	got := formatExit(0x80131505)
	if got != "exit status 2148734213 (0x80131505)" {
		t.Fatalf("got %s", got)
	}
}

func TestCommandLineQuotesPaths(t *testing.T) {
	line := commandLine(`C:\Program Files\vs_setup.exe`, []string{"--passive", "--config", `C:\ProgramData\FenpodAgent\vs config.json`})
	want := `"C:\Program Files\vs_setup.exe" --passive --config "C:\ProgramData\FenpodAgent\vs config.json"`
	if line != want {
		t.Fatalf("line=%s", line)
	}
}
