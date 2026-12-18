//go:build ignore

// Rebuild vector masters and exact-size exports with librsvg and ImageMagick.
//
//	go run generate.go            # SVG masters, PNGs, ICOs, contact sheet
//	go run generate.go -svg-only  # SVG masters only (no external tools)
//
// Run from this directory. Requires rsvg-convert and magick unless -svg-only.
package main

import (
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type state struct{ name, label, accent, ink, cue string }

var states = []state{
	// Pod family: a capsule plate (state colour) holding three panes, like the Fenpod mark.
	{"idle", "Ready", "#10B981", "#0F172A", `<path d="M4 6h2v4H4z M7 6h2v4H7z M10 6h2v4h-2z"/>`},
	{"busy", "Deploying", "#2563EB", "#FFFFFF", `<path d="M4 6h2v4H4z M7 6h2v4H7z" fill-opacity="0.5"/><path d="M10 6h2v4h-2z"/>`},
	{"waiting", "Waiting", "#F59E0B", "#0F172A", `<path d="M5.5 5h2v6h-2z M8.5 5h2v6h-2z"/>`},
	{"warn", "Attention", "#EA580C", "#FFFFFF", `<path d="M7 4.5h2v4H7z M7 9.5h2v2H7z"/>`},
	{"offline", "Offline", "#EF4444", "#FFFFFF", `<path d="M6 11l4-6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>`},
}

func run(args ...string) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", strings.Join(args, " "), err)
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func iconSVG(s state) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="128" height="128" viewBox="0 0 16 16" role="img" aria-label="Fenpod: %[1]s">
  <title>Fenpod: %[1]s</title>
  <rect x="0.5" y="2.5" width="15" height="11" rx="5.5" fill="%[2]s"/>
  <g fill="%[3]s" color="%[3]s">
    %[4]s
  </g>
</svg>
`, s.label, s.accent, s.ink, s.cue)
}

func main() {
	svgOnly := flag.Bool("svg-only", false, "write SVG masters only (no rsvg-convert/magick)")
	flag.Parse()
	root, err := os.Getwd()
	must(err)

	for _, s := range states {
		folder := filepath.Join(root, s.name)
		must(os.MkdirAll(folder, 0o755))
		svgPath := filepath.Join(folder, "icon.svg")
		must(os.WriteFile(svgPath, []byte(iconSVG(s)), 0o644))
		if *svgOnly {
			continue
		}
		for _, size := range []int{16, 32, 64, 128} {
			n := fmt.Sprint(size)
			run("rsvg-convert", "-w", n, "-h", n, "-o", filepath.Join(folder, n+".png"), svgPath)
		}
		// Pack exact-size renders, rather than having an ICO encoder resample a master.
		run("magick", filepath.Join(folder, "16.png"), filepath.Join(folder, "32.png"),
			filepath.Join(folder, "64.png"), filepath.Join(root, s.name+".ico"))
	}
	if *svgOnly {
		fmt.Println("Created 5 SVG masters.")
		return
	}

	// Contact sheet embeds the delivered PNGs at their native dimensions.
	parts := []string{
		`<svg xmlns="http://www.w3.org/2000/svg" width="920" height="430" viewBox="0 0 920 430">`,
		`<rect width="920" height="430" fill="#E2E8F0"/>`,
		`<g font-family="Helvetica,Arial,sans-serif"><text x="28" y="35" font-size="20" font-weight="700" fill="#0F172A">Fenpod · tray icon family</text>`,
		`<text x="28" y="59" font-size="13" fill="#475569">Pod capsule / native 32 px and 16 px exports / static state cues</text>`,
	}
	themes := [][3]string{{"#F8FAFC", "#0F172A", "#475569"}, {"#111827", "#F8FAFC", "#CBD5E1"}}
	for row, th := range themes {
		bg, fg, secondary := th[0], th[1], th[2]
		y := 80 + row*164
		theme := "LIGHT"
		if row != 0 {
			theme = "DARK"
		}
		parts = append(parts,
			fmt.Sprintf(`<rect x="16" y="%d" width="888" height="152" rx="12" fill="%s"/>`, y, bg),
			fmt.Sprintf(`<text x="30" y="%d" font-size="12" fill="%s">%s</text>`, y+25, secondary, theme))
		for col, s := range states {
			x := 145 + col*160
			for _, sd := range [][2]int{{32, -28}, {16, 20}} {
				size, dx := sd[0], sd[1]
				raw, err := os.ReadFile(filepath.Join(root, s.name, fmt.Sprintf("%d.png", size)))
				must(err)
				parts = append(parts, fmt.Sprintf(`<image x="%d" y="%d" width="%d" height="%d" href="data:image/png;base64,%s"/>`,
					x+dx, y+44+(32-size)/2, size, size, base64.StdEncoding.EncodeToString(raw)))
			}
			parts = append(parts,
				fmt.Sprintf(`<text x="%d" y="%d" text-anchor="middle" font-size="14" font-weight="700" fill="%s">%s</text>`, x, y+103, fg, s.label),
				fmt.Sprintf(`<text x="%d" y="%d" text-anchor="middle" font-size="12" fill="%s">%s · %s</text>`, x, y+125, secondary, s.name, s.accent))
		}
	}
	parts = append(parts, `</g></svg>`)
	sheet := filepath.Join(root, "contact-sheet.svg")
	must(os.WriteFile(sheet, []byte(strings.Join(parts, "\n")), 0o644))
	run("rsvg-convert", "-o", filepath.Join(root, "contact-sheet.png"), sheet)
	fmt.Println("Created 20 PNGs, 5 SVG masters, 5 ICOs, and contact sheet.")
}
