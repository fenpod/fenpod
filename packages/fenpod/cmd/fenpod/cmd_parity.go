package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/guestrecipe"
	"github.com/fenpod/fenpod/packages/fenpod/internal/imagedl"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vminput"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vmscreenshot"
)

func cmdCatalogValidateURLManifest(args []string) error {
	format := "json"
	path := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			path = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod catalog validate-url-manifest <manifest.json>", a)
		}
	}
	if path == "" {
		return fmt.Errorf("usage: fenpod catalog validate-url-manifest <manifest.json>")
	}
	doc, err := catalog.LoadGuestURLCatalogManifest(path)
	if err != nil {
		return err
	}
	items, _ := doc["items"].([]any)
	if format == "text" {
		fmt.Printf("ok items=%d path=%s\n", len(items), path)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "path": path, "item_count": len(items),
	})
}

func cmdCatalogUpdate(args []string) error {
	return cmdUpdate(append([]string{"--catalog-only"}, args...))
}

func cmdImageReleases(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod image releases list [image-id]")
	}
	switch args[0] {
	case "list":
		return cmdImageReleasesList(args[1:])
	default:
		return fmt.Errorf("usage: fenpod image releases list [image-id]")
	}
}

func cmdImageReleasesList(args []string) error {
	format := "json"
	imageID := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			imageID = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	listing, err := imagedl.ListImageReleases(imageID, "")
	if err != nil {
		return err
	}
	if format == "text" {
		for _, r := range listing.Releases {
			fmt.Printf("%s\t%s\trank=%d\tbuild=%d\t%s\n", r.ImageID, r.ReleaseKey, r.Rank, r.BuildMajor, r.Availability)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(listing)
}

func cacheHarnessRoot() (string, error) {
	if proj, err := project.LoadForCLI("."); err == nil {
		return proj.HarnessRoot, nil
	}
	return paths.ResolveHarnessRoot("")
}

func cmdVMScreenshot(args []string) error {
	format := "json"
	label := "capture"
	keepPPM := false
	var vt vmTarget
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--keep-ppm":
			keepPPM = true
		case a == "--label":
			if i+1 >= len(args) {
				return fmt.Errorf("--label requires a value")
			}
			i++
			label = args[i]
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod vm-screenshot [--vm-name NAME] [--label LABEL]", a)
		}
	}
	vmName := vt.resolve()
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	res := vmscreenshot.Capture(vmDir, label, keepPPM, "")
	payload := map[string]any{
		"ok": res.OK, "implementation": "go", "vm_name": vmName, "vm_dir": vmDir,
		"png_path": res.PNGPath, "detail": res.Detail,
	}
	if format == "text" {
		if !res.OK {
			return fmt.Errorf("%s", res.Detail)
		}
		fmt.Println(res.PNGPath)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("vm-screenshot failed")
	}
	return nil
}

func cmdVMInput(args []string) error {
	format := "json"
	var vt vmTarget
	action := ""
	button := "left"
	double := false
	width, height := 0, 0 // 0 = the guest screen size (latest screenshot)
	var positionals []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--double":
			double = true
		case a == "--button":
			if i+1 >= len(args) {
				return fmt.Errorf("--button requires left|right|middle")
			}
			i++
			button = args[i]
		case a == "--width":
			if i+1 >= len(args) {
				return fmt.Errorf("--width requires pixels")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return err
			}
			width = n
		case a == "--height":
			if i+1 >= len(args) {
				return fmt.Errorf("--height requires pixels")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return err
			}
			height = n
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case !strings.HasPrefix(a, "-"):
			if action == "" {
				action = a
			} else {
				positionals = append(positionals, a)
			}
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod vm-input key|type|move|click …", a)
		}
	}
	if action == "" {
		return fmt.Errorf("usage: fenpod vm-input key <combo>|type <text>|move <x> <y>|click <x> <y>")
	}
	vmName := vt.resolve()
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	if width <= 0 || height <= 0 {
		w, h := guestScreenSize(vmDir)
		if width <= 0 {
			width = w
		}
		if height <= 0 {
			height = h
		}
	}
	sock := qemu.CommandSocketPath(vmDir)
	var res vminput.Result
	switch strings.ToLower(action) {
	case "key":
		if len(positionals) < 1 {
			return fmt.Errorf("usage: fenpod vm-input key <combo>")
		}
		res = vminput.SendKeyCombo(sock, positionals[0], 0)
	case "type":
		if len(positionals) < 1 {
			return fmt.Errorf("usage: fenpod vm-input type <text>")
		}
		res = vminput.TypeText(sock, strings.Join(positionals, " "), 0)
	case "move":
		if len(positionals) < 2 {
			return fmt.Errorf("usage: fenpod vm-input move <x> <y>")
		}
		x, _ := strconv.Atoi(positionals[0])
		y, _ := strconv.Atoi(positionals[1])
		res = vminput.MovePointer(sock, x, y, width, height)
	case "click":
		if len(positionals) < 2 {
			return fmt.Errorf("usage: fenpod vm-input click <x> <y>")
		}
		x, _ := strconv.Atoi(positionals[0])
		y, _ := strconv.Atoi(positionals[1])
		res = vminput.Click(sock, x, y, width, height, button, double)
	default:
		return fmt.Errorf("unknown action %q (key|type|move|click)", action)
	}
	payload := map[string]any{
		"ok": res.OK, "implementation": "go", "vm_name": vmName, "action": action, "detail": res.Detail,
	}
	if format == "text" {
		if !res.OK {
			return fmt.Errorf("%s", res.Detail)
		}
		fmt.Println("ok")
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("vm-input failed")
	}
	return nil
}

func cmdGuestInstallState(args []string) error {
	format := "json"
	var vt vmTarget
	var components []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--component":
			if i+1 >= len(args) {
				return fmt.Errorf("--component requires a name")
			}
			i++
			components = append(components, args[i])
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName := vt.resolve()
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	c, err := agent.ClientForVMDir(vmDir)
	if err != nil {
		return err
	}
	harness, _ := paths.ResolveHarnessRoot("")
	run, err := c.RunInstallStateCheck(harness, "", components, 180*time.Second)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"ok": run.OK, "implementation": "go", "backend": "agent",
		"vm_name": vmName, "exit_code": run.ExitCode, "error": run.Error, "data": run.Data,
	}
	if format == "text" {
		if !run.OK {
			return fmt.Errorf("guest-install-state failed: %s", run.Error)
		}
		fmt.Println("guest-install-state ok")
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !run.OK {
		return fmt.Errorf("guest-install-state failed")
	}
	return nil
}

func cmdGuestProbe(args []string) error {
	format := "json"
	var vt vmTarget
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName := vt.resolve()
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	c, err := agent.ClientForVMDir(vmDir)
	if err != nil {
		return err
	}
	harness, _ := paths.ResolveHarnessRoot("")
	run, err := c.RunChannelProbe(harness, "", 180*time.Second)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"ok": run.OK, "implementation": "go", "backend": "agent", "task": "fenpod.probe-plan",
		"vm_name": vmName, "exit_code": run.ExitCode, "error": run.Error, "data": run.Data,
	}
	if format == "text" {
		if !run.OK {
			return fmt.Errorf("guest-probe failed: %s", run.Error)
		}
		fmt.Println("guest-probe ok")
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !run.OK {
		return fmt.Errorf("guest-probe failed")
	}
	return nil
}

func cmdGuestRecipe(args []string) error {
	format := "json"
	var vt vmTarget
	recipe := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case !strings.HasPrefix(a, "-"):
			recipe = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod guest-recipe <dotnet|rust>", a)
		}
	}
	if recipe == "" {
		return fmt.Errorf("usage: fenpod guest-recipe <%s>", strings.Join(guestrecipe.KnownRecipes(), "|"))
	}
	vmName := vt.resolve()
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	c, err := agent.ClientForVMDir(vmDir)
	if err != nil {
		return err
	}
	harness, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return err
	}
	res, err := guestrecipe.Run(c, harness, recipe, 30*time.Minute)
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
	} else if err != nil {
		return err
	} else {
		fmt.Printf("guest-recipe %s ok\n", recipe)
	}
	return err
}

func cmdGuestTools(args []string) error {
	format := "json"
	var vt vmTarget
	probe := true
	provision := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--no-probe":
			probe = false
		case a == "--provision-check":
			provision = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName := vt.resolve()
	payload := map[string]any{"ok": true, "implementation": "go", "vm_name": vmName}
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	c, err := agent.ClientForVMDir(vmDir)
	if err != nil {
		return err
	}
	harness, _ := paths.ResolveHarnessRoot("")
	if probe {
		run, err := c.RunChannelProbe(harness, "", 180*time.Second)
		if err != nil || !run.OK {
			payload["ok"] = false
			msg := run.Error
			if err != nil {
				msg = err.Error()
			}
			payload["probe_error"] = msg
		} else {
			payload["probe"] = "ok"
		}
	}
	if provision {
		run := c.RunGuestProvisionCheckTask(120 * time.Second)
		if !run.OK {
			payload["ok"] = false
			payload["provision_error"] = run.Error
		} else {
			payload["provision"] = "ok"
		}
	}
	if format == "text" {
		if ok, _ := payload["ok"].(bool); !ok {
			return fmt.Errorf("guest-tools failed")
		}
		fmt.Println("guest-tools ok")
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if ok, _ := payload["ok"].(bool); !ok {
		return fmt.Errorf("guest-tools failed")
	}
	return nil
}

func cmdProjectState(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod project state plan|apply|show …")
	}
	switch args[0] {
	case "plan", "apply", "show", "init", "add", "remove", "validate":
		return cmdState(args)
	default:
		return fmt.Errorf("usage: fenpod project state plan|apply|show …")
	}
}
