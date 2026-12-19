package virtio

import (
	"fmt"
	"os"
	"sync"
)

// DriverTreeFetcher downloads only the named folders of the virtio-win ISO at url
// into destRoot (laid out as in the ISO). It must leave destRoot untouched when
// it fails.
type DriverTreeFetcher func(url, destRoot string, folders []string) error

var (
	fetcherMu         sync.RWMutex
	driverTreeFetcher DriverTreeFetcher
)

// RegisterDriverTreeFetcher sets the partial fetcher. Community registers none and
// downloads the whole ISO.
func RegisterDriverTreeFetcher(f DriverTreeFetcher) {
	fetcherMu.Lock()
	defer fetcherMu.Unlock()
	driverTreeFetcher = f
}

// FetchDriverTree tries the registered fetcher against each download URL. It
// reports false when there is no fetcher, it is switched off
// (FENPOD_QEMU_VIRTIO_PARTIAL_FETCH=0), or every URL failed — the caller then
// downloads the whole ISO as before.
func FetchDriverTree(destRoot string, folders []string) bool {
	fetcherMu.RLock()
	f := driverTreeFetcher
	fetcherMu.RUnlock()
	if f == nil || !AutoEnabled() || len(folders) == 0 {
		return false
	}
	switch os.Getenv("FENPOD_QEMU_VIRTIO_PARTIAL_FETCH") {
	case "0", "false", "no", "off":
		return false
	}
	for _, url := range DownloadURLs() {
		err := f(url, destRoot, folders)
		if err == nil {
			return true
		}
		fmt.Fprintf(os.Stderr, "Could not fetch only the drivers from %s (%v): downloading the whole driver ISO instead\n", url, err)
	}
	return false
}
