//go:build !unix

package scratch

import "fmt"

func diskFreeBytes(path string) (uint64, error) {
	return 0, fmt.Errorf("disk free check unsupported on this platform (%s)", path)
}
