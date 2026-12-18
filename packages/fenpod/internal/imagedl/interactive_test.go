package imagedl

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	testARMURL = "https://software.download.prss.microsoft.com/db/26200.6584.250915-1905.25h2_ge_release_svc_refresh_CLIENT_CONSUMER_a64fre_en-us.iso?t=2"
	testX64URL = "https://software.download.prss.microsoft.com/db/Win11_25H2_English_x64.iso?t=1"
)

func testARMProduct() Product {
	return Product{
		ImageID: "win11-client-arm64", ProductEditionID: 3324,
		Referer:   "https://example.invalid/software-download/windows11arm64",
		GuestArch: "arm64", ReleaseLabel: "test", BuildMajor: 26100,
		Language: "English (United States)", Locale: "en-US",
	}
}

func TestResolveModeFromEnv(t *testing.T) {
	cases := []struct{ interactive, manual string }{{"", ""}, {"1", ""}, {"", "1"}, {"1", "yes"}, {"0", "0"}}
	want := []ResolveMode{ResolveModeAuto, ResolveModeInteractive, ResolveModeManual, ResolveModeManual, ResolveModeAuto}
	for i, c := range cases {
		t.Setenv(InteractiveEnv, c.interactive)
		t.Setenv(ManualEnv, c.manual)
		if got := ResolveModeFromEnv(); got != want[i] {
			t.Errorf("%+v: got %q want %q", c, got, want[i])
		}
	}
}

func TestInteractiveTimeout(t *testing.T) {
	t.Setenv(InteractiveTimeoutEnv, "")
	if interactiveTimeout() != 10*time.Minute {
		t.Fatal(interactiveTimeout())
	}
	t.Setenv(InteractiveTimeoutEnv, "30")
	if interactiveTimeout() != 30*time.Second {
		t.Fatal(interactiveTimeout())
	}
	t.Setenv(InteractiveTimeoutEnv, "junk")
	if interactiveTimeout() != 10*time.Minute {
		t.Fatal(interactiveTimeout())
	}
}

func TestShouldSuggestInteractive(t *testing.T) {
	sentinel := errors.New("Microsoft download link failed: Sentinel marked this request as rejected.")
	other := errors.New("dial tcp: no route to host")
	cases := []struct {
		err       error
		in, out   bool
		wantShown bool
	}{
		{sentinel, true, true, true},
		{fmt.Errorf("wrapped: %w", sentinel), true, true, true},
		{errors.New("Microsoft download API returned HTML (bot protection?)"), true, true, true},
		{sentinel, false, true, false},
		{sentinel, true, false, false},
		{other, true, true, false},
		{nil, true, true, false},
	}
	for i, c := range cases {
		if got := ShouldSuggestInteractive(c.err, c.in, c.out); got != c.wantShown {
			t.Errorf("case %d: got %v", i, got)
		}
	}
	h := InteractiveHint("win11-client-arm64")
	// --interactive is offered only with the browser extension; --manual always.
	if strings.Contains(h, "--interactive") != HasBrowserSupport() || !strings.Contains(h, "--manual") {
		t.Fatal(h)
	}
}

func TestValidateManualISOURL(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	future := fmt.Sprintf("&P1=%d&P2=601", now.Add(20*time.Hour).Unix())
	past := fmt.Sprintf("&P1=%d&P2=601", now.Add(-time.Hour).Unix())
	ok := []struct{ in, want string }{
		{testARMURL, testARMURL},
		{"  " + testARMURL + "\n", testARMURL},
		{`"` + testARMURL + future + `"`, testARMURL + future},
		{"<" + testARMURL + ">", testARMURL},
		{"https://download.prss.microsoft.com/x/Win11_ARM64.ISO", "https://download.prss.microsoft.com/x/Win11_ARM64.ISO"},
	}
	for _, c := range ok {
		got, err := ValidateManualISOURL(c.in, "arm64", now)
		if err != nil || got != c.want {
			t.Errorf("%q: got %q %v", c.in, got, err)
		}
	}
	bad := []struct{ in, wantErr string }{
		{"", "empty"},
		{"http://software.download.prss.microsoft.com/db/a64fre.iso", "not a Microsoft ISO"},
		{"https://software.download.prss.microsoft.com.evil.example/db/a64fre.iso", "not a Microsoft ISO"},
		{"https://evil.example/download.prss.microsoft.com/a64fre.iso", "not a Microsoft ISO"},
		{"https://www.microsoft.com/en-us/software-download/windows11arm64", "not a Microsoft ISO"},
		{"https://software.download.prss.microsoft.com/db/readme.txt", "not a Microsoft ISO"},
		{testX64URL, "needs arm64"},
		{testARMURL + past, "expired"},
	}
	for _, c := range bad {
		if _, err := ValidateManualISOURL(c.in, "arm64", now); err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%q: %v (want %q)", c.in, err, c.wantErr)
		}
	}
}

func TestResolveProductManual(t *testing.T) {
	p := testARMProduct()
	var opened string
	open := func(u string) error { opened = u; return nil }

	var out bytes.Buffer
	in := strings.NewReader("not a link\n" + testX64URL + "\n" + testARMURL + "\n")
	got, err := resolveProductManual(p, in, &out, open, true)
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if opened != p.Referer || got.URL != testARMURL || got.BuildMajor != 26200 || got.GuestArch != "arm64" ||
		got.ReleaseLabel != "test" || got.ProductEditionID != 3324 || !strings.HasSuffix(got.Filename, "_en-us.iso") {
		t.Fatalf("opened=%q %+v", opened, got)
	}
	if s := out.String(); !strings.Contains(s, "not a Microsoft ISO") || !strings.Contains(s, "needs arm64") ||
		!strings.Contains(s, "24 hours") || !strings.Contains(s, "Arm64 Download") {
		t.Fatal(s)
	}

	// Browser could not be opened: the URL is printed instead.
	out.Reset()
	if _, err := resolveProductManual(p, strings.NewReader(testARMURL+"\n"), &out, func(string) error { return errors.New("no xdg-open") }, true); err != nil ||
		!strings.Contains(out.String(), "Open this page in any browser") {
		t.Fatalf("%v %s", err, out.String())
	}

	// Empty line aborts; EOF aborts; not a TTY refuses up front and points at --url.
	if _, err := resolveProductManual(p, strings.NewReader("\n"), &out, open, true); err == nil || !strings.Contains(err.Error(), "aborted") {
		t.Fatal(err)
	}
	if _, err := resolveProductManual(p, strings.NewReader(""), &out, open, true); err == nil {
		t.Fatal("EOF should abort")
	}
	if _, err := resolveProductManual(p, strings.NewReader("junk\njunk\njunk\n"+testARMURL+"\n"), &out, open, true); err == nil {
		t.Fatal("three bad attempts should fail")
	}
	opened = ""
	if _, err := resolveProductManual(p, strings.NewReader(testARMURL+"\n"), &out, open, false); err == nil ||
		!strings.Contains(err.Error(), "--url") || opened != "" {
		t.Fatalf("%v opened=%q", err, opened)
	}

	// Language that does not match the manifest: accepted, with a warning.
	out.Reset()
	fr := "https://software.download.prss.microsoft.com/db/26200.1.250915-1905.25h2_ge_release_CLIENT_CONSUMER_a64fre_fr-fr.iso?t=3"
	if _, err := resolveProductManual(p, strings.NewReader(fr+"\n"), &out, open, true); err != nil || !strings.Contains(out.String(), "Warning:") {
		t.Fatalf("%v %s", err, out.String())
	}
}

func TestUserGuidedModeRouting(t *testing.T) {
	origI, origM, origJSON := interactiveResolver, manualResolver, JSONGetFn
	t.Cleanup(func() { interactiveResolver, manualResolver, JSONGetFn = origI, origM, origJSON })
	JSONGetFn = func(*http.Client, string, string) (map[string]any, error) {
		t.Fatal("user-guided mode must not call the headless connector")
		return nil, nil
	}
	var called string
	interactiveResolver = func(p Product) (ResolvedMicrosoftISO, error) {
		called = "interactive:" + p.Referer
		return ResolvedMicrosoftISO{URL: testARMURL}, nil
	}
	manualResolver = func(p Product) (ResolvedMicrosoftISO, error) {
		called = "manual:" + p.Referer
		return ResolvedMicrosoftISO{URL: testARMURL}, nil
	}
	entry := map[string]any{"microsoft_download": map[string]any{
		"product_edition_id": 3324.0, "referer": "https://fake.invalid/page", "guest_arch": "arm64",
	}}

	t.Setenv(InteractiveEnv, "1")
	t.Setenv(ManualEnv, "")
	if _, err := ResolveMicrosoftISOWithBrowserFallback("win11-client-arm64", entry, true, ""); err != nil || called != "interactive:https://fake.invalid/page" {
		t.Fatalf("%v %q", err, called)
	}
	t.Setenv(ManualEnv, "1")
	if _, err := ResolveMicrosoftISOWithBrowserFallback("win11-client-arm64", entry, true, ""); err != nil || called != "manual:https://fake.invalid/page" {
		t.Fatalf("%v %q", err, called)
	}
	if _, err := ResolveMicrosoftISOWithBrowserFallback("ws2022-eval-x64", nil, true, ""); err == nil {
		t.Fatal("direct-download images have no picker product")
	}
}
