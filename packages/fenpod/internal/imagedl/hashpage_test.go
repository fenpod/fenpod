package imagedl

import "testing"

func TestParseMicrosoftISOHashTable(t *testing.T) {
	html := `
| Language | SHA256 |
| English 64-bit | AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA |
| French 64-bit | BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB |
`
	table := ParseMicrosoftISOHashTable(html)
	if len(table) != 2 {
		t.Fatalf("%+v", table)
	}
	got := PickMicrosoftISOSHA256(table, "English 64-bit")
	if got != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("%q", got)
	}
	if HashLocaleForLanguage("English (United States)") != "English 64-bit" {
		t.Fatal(HashLocaleForLanguage("English (United States)"))
	}
}

func TestBrowserBridgeForced(t *testing.T) {
	t.Cleanup(func() { BrowserBridgeFn = nil })
	BrowserBridgeFn = func(imageID, _ string) (ResolvedMicrosoftISO, error) {
		return ResolvedMicrosoftISO{URL: "https://cdn.example/x.iso", Filename: "x.iso", GuestArch: "arm64"}, nil
	}
	t.Setenv("FENPOD_MICROSOFT_DOWNLOAD_USE_BROWSER", "1")
	got, err := ResolveMicrosoftISOWithBrowserFallback("win11-client-arm64", nil, true, "")
	if err != nil || got.Filename != "x.iso" {
		t.Fatalf("%+v %v", got, err)
	}
}
