package qemu

import (
	"os"
	"path/filepath"
	"strings"
)

const pflashSize = 67_108_864

func EnsureAArch64PFlash(vmDir, codeSource string, resetVars bool) (code, varsImg string, err error) {
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		return "", "", err
	}
	code = filepath.Join(vmDir, "edk2-aarch64-code.fd")
	varsImg = filepath.Join(vmDir, "edk2-aarch64-vars.fd")
	if _, err := os.Stat(code); err != nil {
		raw, err := os.ReadFile(codeSource)
		if err != nil {
			return "", "", err
		}
		if err := os.WriteFile(code, raw, 0o644); err != nil {
			return "", "", err
		}
	}
	st, err := os.Stat(varsImg)
	if resetVars || err != nil || st.Size() != pflashSize {
		if err := os.WriteFile(varsImg, make([]byte, pflashSize), 0o644); err != nil {
			return "", "", err
		}
	}
	return code, varsImg, nil
}

func AArch64PFlashArgs(codeImage, varsImage string) []string {
	return []string{
		"-drive", "if=pflash,format=raw,readonly=on,file=" + codeImage,
		"-drive", "if=pflash,format=raw,file=" + varsImage,
	}
}

func SplitOVMFVarsTemplate(codeSource string) string {
	name := filepath.Base(codeSource)
	dir := filepath.Dir(codeSource)
	for _, p := range []struct {
		codeTag  string
		varsTags []string
	}{
		{"_CODE", []string{"_VARS"}},
		{"-code", []string{"-vars"}},
	} {
		if !strings.Contains(name, p.codeTag) {
			continue
		}
		stem, tail, ok := strings.Cut(name, p.codeTag)
		if !ok {
			continue
		}
		dot := strings.SplitN(tail, ".", 2)
		prefix := tail
		if len(dot) > 0 {
			prefix = dot[0]
		}
		for _, varsTag := range p.varsTags {
			cands := []string{
				stem + varsTag + tail,
				stem + varsTag + prefix + ".fd",
				"edk2-i386" + varsTag + ".fd",
			}
			for _, cand := range cands {
				path := filepath.Join(dir, cand)
				if st, err := os.Stat(path); err == nil && !st.IsDir() {
					return path
				}
			}
		}
	}
	return ""
}

func EnsureX86PFlash(vmDir, codeSource, varsTemplate string, resetVars bool) (code, varsImg string, err error) {
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		return "", "", err
	}
	varsImg = filepath.Join(vmDir, "ovmf-vars.fd")
	needCopy := resetVars
	if _, err := os.Stat(varsImg); err != nil {
		needCopy = true
	}
	if needCopy {
		raw, err := os.ReadFile(varsTemplate)
		if err != nil {
			return "", "", err
		}
		if err := os.WriteFile(varsImg, raw, 0o644); err != nil {
			return "", "", err
		}
	}
	return codeSource, varsImg, nil
}
