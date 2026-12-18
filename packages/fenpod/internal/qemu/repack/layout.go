package repack

import (
	"io"
	"os"
	"path/filepath"
)

// HasWindowsInstallLayout reports UEFI boot image or sources/*.wim|esd.
func HasWindowsInstallLayout(dest string) bool {
	if fileExists(filepath.Join(dest, EFINopromptRel)) || fileExists(filepath.Join(dest, EFIEfisysRel)) {
		return true
	}
	sources := filepath.Join(dest, "sources")
	for _, name := range []string{"boot.wim", "install.wim", "install.esd"} {
		if fileExists(filepath.Join(sources, name)) {
			return true
		}
	}
	return false
}

// EnsureNopromptEFIBootImage clones efisys.bin → efisys_noprompt.bin when needed.
func EnsureNopromptEFIBootImage(isoRoot string) error {
	noprompt := filepath.Join(isoRoot, EFINopromptRel)
	if fileExists(noprompt) {
		return nil
	}
	efisys := filepath.Join(isoRoot, EFIEfisysRel)
	if !fileExists(efisys) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(noprompt), 0o755); err != nil {
		return err
	}
	return copyFile(efisys, noprompt)
}

// MakeTreeWritable adds write bits so Autounattend/drivers can be injected.
func MakeTreeWritable(root string) {
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d == nil {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		mode := info.Mode()
		if d.IsDir() {
			_ = os.Chmod(path, mode|0o300)
		} else {
			_ = os.Chmod(path, mode|0o200)
		}
		return nil
	})
	if info, err := os.Stat(root); err == nil {
		_ = os.Chmod(root, info.Mode()|0o300)
	}
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
