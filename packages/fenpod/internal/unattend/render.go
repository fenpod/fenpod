package unattend

import (
	"fmt"
	"html"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

var (
	placeholderRE = regexp.MustCompile(`@@FENPOD_[A-Z0-9_]+@@`)
	condRE        = regexp.MustCompile(
		`(?s)@@FENPOD_COND_(IS_FIRMWARE_UEFI|IS_NOT_FIRMWARE_UEFI|` +
			`IS_USER_LOGIN_ADMINISTRATOR|IS_USER_LOGIN_NOT_ADMINISTRATOR)@@` +
			`(.*?)` +
			`@@FENPOD_COND_END@@`,
	)
	legacyPostRE = regexp.MustCompile(
		`(?s)\s*<SynchronousCommand wcm:action="add">\s*` +
			`<Order>2</Order>\s*` +
			`<Description>.*?</Description>\s*` +
			`<CommandLine>cmd\.exe /c .*?POST\.CMD.*?</CommandLine>\s*` +
			`</SynchronousCommand>\s*`,
	)
)

// RenderParams are substituted into the bundled template.
type RenderParams struct {
	ImageIndex   int
	VMUser       string
	VMPassword   string
	VMHostname   string
	OSArch       string
	FirmwareUEFI bool
	Locale       string
	Language     string
	TimeZone     string
	UserFullName string
	ProductKey   string
}

// DefaultRenderParams fills common defaults for create-vm.
func DefaultRenderParams() RenderParams {
	arch := "amd64"
	if runtime.GOARCH == "arm64" {
		arch = "arm64"
	}
	return RenderParams{
		ImageIndex:   1,
		VMUser:       env.DefaultVMUser(),
		VMPassword:   env.DefaultVMPassword(),
		VMHostname:   env.DefaultVMHostname(),
		OSArch:       arch,
		FirmwareUEFI: true,
		Locale:       "en-US",
		Language:     "en-US",
		TimeZone:     "Central European Standard Time",
		UserFullName: "Fenpod User",
	}
}

func hostnameNetBIOS(fqdn string) string {
	host := strings.TrimSpace(fqdn)
	if i := strings.IndexByte(host, '.'); i >= 0 {
		host = host[:i]
	}
	if host == "" {
		return "FENPOD"
	}
	if len(host) > 15 {
		return host[:15]
	}
	return host
}

func userIsBuiltinAdministrator(login string) bool {
	return strings.EqualFold(strings.TrimSpace(login), "administrator")
}

func expandConditionals(text string, p RenderParams) string {
	userAdmin := userIsBuiltinAdministrator(p.VMUser)
	return condRE.ReplaceAllStringFunc(text, func(m string) string {
		sub := condRE.FindStringSubmatch(m)
		if len(sub) < 3 {
			return ""
		}
		tag, body := sub[1], sub[2]
		keep := false
		switch tag {
		case "IS_FIRMWARE_UEFI":
			keep = p.FirmwareUEFI
		case "IS_NOT_FIRMWARE_UEFI":
			keep = !p.FirmwareUEFI
		case "IS_USER_LOGIN_ADMINISTRATOR":
			keep = userAdmin
		case "IS_USER_LOGIN_NOT_ADMINISTRATOR":
			keep = !userAdmin
		}
		if keep {
			return body
		}
		return ""
	})
}

// RenderText expands @@FENPOD_*@@ tokens in template XML.
func RenderText(templateText string, p RenderParams) (string, error) {
	if p.OSArch == "" {
		p.OSArch = DefaultRenderParams().OSArch
	}
	if p.Locale == "" {
		p.Locale = "en-US"
	}
	if p.Language == "" {
		p.Language = "en-US"
	}
	if p.TimeZone == "" {
		p.TimeZone = "Central European Standard Time"
	}
	if p.UserFullName == "" {
		p.UserFullName = "Fenpod User"
	}
	if p.ImageIndex <= 0 {
		p.ImageIndex = 1
	}
	text := expandConditionals(templateText, p)
	pwd := html.EscapeString(p.VMPassword)
	inserts := map[string]string{
		"FENPOD_INSERT_OS_ARCH_ATTRIB_DQ":              p.OSArch,
		"FENPOD_INSERT_DASH_LOCALE":                    p.Locale,
		"FENPOD_INSERT_LANGUAGE":                       p.Language,
		"FENPOD_INSERT_IMAGE_INDEX_ELEMENT":            fmt.Sprintf("%d", p.ImageIndex),
		"FENPOD_INSERT_HOSTNAME_WITHOUT_DOMAIN_MAX_15": hostnameNetBIOS(p.VMHostname),
		"FENPOD_INSERT_USER_LOGIN_ELEMENT":             html.EscapeString(p.VMUser),
		"FENPOD_INSERT_USER_FULL_NAME_ELEMENT":         html.EscapeString(p.UserFullName),
		"FENPOD_INSERT_USER_PASSWORD_ELEMENT":          pwd,
		"FENPOD_INSERT_ROOT_PASSWORD_ELEMENT":          pwd,
		"FENPOD_INSERT_TIME_ZONE_WIN_NAME":             p.TimeZone,
		"FENPOD_INSERT_PRODUCT_KEY_ELEMENT":            html.EscapeString(p.ProductKey),
		"FENPOD_INSERT_AUXILIARY_INSTALL_DIR":          "",
	}
	for key, value := range inserts {
		text = strings.ReplaceAll(text, "@@"+key+"@@", value)
	}
	text = legacyPostRE.ReplaceAllString(text, "")
	leftover := placeholderRE.FindAllString(text, -1)
	if len(leftover) > 0 {
		uniq := map[string]bool{}
		for _, t := range leftover {
			uniq[t] = true
		}
		keys := make([]string, 0, len(uniq))
		for k := range uniq {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return "", fmt.Errorf("unexpanded autounattend placeholders: %s", strings.Join(keys, ", "))
	}
	return text, nil
}

// RenderFile expands placeholders in-place.
func RenderFile(path string, p RenderParams) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	rendered, err := RenderText(string(raw), p)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(rendered), 0o644)
}

// HasPlaceholders reports whether text still contains @@FENPOD_*@@ tokens.
func HasPlaceholders(text string) bool {
	return placeholderRE.MatchString(text)
}
