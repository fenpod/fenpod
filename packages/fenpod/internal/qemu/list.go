package qemu

import (
	"os"
	"path/filepath"
	"sort"
)

type VMInfo struct {
	Name  string  `json:"name"`
	Dir   string  `json:"dir"`
	State VMState `json:"state"`
	Disk  string  `json:"disk,omitempty"`
}

// ListVMs enumerates ~/.fenpod/qemu/* that look like VM dirs.
func ListVMs() ([]VMInfo, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	root := filepath.Join(home, ".fenpod", "qemu")
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []VMInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		dir, state, err := InspectVM(name)
		if err != nil {
			continue
		}
		info := VMInfo{Name: name, Dir: dir, State: state}
		if state != VMAbsent {
			info.Disk = DiskPath(dir, name)
		}
		// Include dirs even if absent disk (incomplete create) when launch-spec or any file present.
		if state == VMAbsent {
			if st, err := os.Stat(LaunchSpecPath(dir)); err != nil || st.IsDir() {
				continue
			}
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
