package installcache

import (
	"errors"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/repack"
)

func seams(t *testing.T, meta repack.Metadata, metaErr error) {
	t.Helper()
	pm, pp, pl := readMetadata, detectProfile, loadSpec
	t.Cleanup(func() { readMetadata, detectProfile, loadSpec = pm, pp, pl })
	readMetadata = func(string) (repack.Metadata, error) { return meta, metaErr }
	detectProfile = func() (qemu.LaunchProfile, error) {
		return qemu.LaunchProfile{QEMUBinary: "qemu-system-x86_64", Firmware: "/fw/OVMF_CODE.fd"}, nil
	}
}

func goodSpec() qemu.CreateVmSpec {
	return qemu.CreateVmSpec{VMName: "vm1", WindowsISO: "/cache/install.iso", InstallISORepacked: true}
}

func goodMeta() repack.Metadata {
	return repack.Metadata{Fingerprint: "abc", SourceISO: "/iso/win.iso", ProvisioningEmbedded: true, AgentToken: " tok \n"}
}

func TestRequestForDescribesTheInstall(t *testing.T) {
	seams(t, goodMeta(), nil)
	req, ok := RequestFor(goodSpec(), "/vms/vm1")
	if !ok {
		t.Fatal("want a request")
	}
	want := ext.InstalledDiskRequest{
		VMName: "vm1", VMDir: "/vms/vm1", DiskPath: "/vms/vm1/vm1.qcow2",
		InstallISO: "/cache/install.iso", InstallFingerprint: "abc", AgentToken: "tok",
		DiskGB: 64, Arch: "amd64", Firmware: "/fw/OVMF_CODE.fd",
	}
	if req != want {
		t.Fatalf("got %+v\nwant %+v", req, want)
	}
}

func TestRequestForRefusesInstallsItCannotIdentify(t *testing.T) {
	cases := map[string]func(*qemu.CreateVmSpec, *repack.Metadata, *error){
		"attended install":          func(s *qemu.CreateVmSpec, _ *repack.Metadata, _ *error) { s.AttendedInstall = true },
		"media not prepared":        func(s *qemu.CreateVmSpec, _ *repack.Metadata, _ *error) { s.InstallISORepacked = false },
		"no media":                  func(s *qemu.CreateVmSpec, _ *repack.Metadata, _ *error) { s.WindowsISO = "" },
		"no metadata":               func(_ *qemu.CreateVmSpec, _ *repack.Metadata, e *error) { *e = errors.New("missing") },
		"no fingerprint":            func(_ *qemu.CreateVmSpec, m *repack.Metadata, _ *error) { m.Fingerprint = "" },
		"attended minimal media":    func(_ *qemu.CreateVmSpec, m *repack.Metadata, _ *error) { m.AttendedMinimal = true },
		"no token in the media":     func(_ *qemu.CreateVmSpec, m *repack.Metadata, _ *error) { m.AgentToken = "" },
		"provisioning not in media": func(_ *qemu.CreateVmSpec, m *repack.Metadata, _ *error) { m.ProvisioningEmbedded = false },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			spec, meta := goodSpec(), goodMeta()
			var metaErr error
			mutate(&spec, &meta, &metaErr)
			seams(t, meta, metaErr)
			if _, ok := RequestFor(spec, "/vms/vm1"); ok {
				t.Fatal("must not offer this install for reuse")
			}
		})
	}
}

func TestStoreHonoursTheSwitch(t *testing.T) {
	prev := ext.GetInstalledDiskCache()
	t.Cleanup(func() { ext.RegisterInstalledDiskCache(prev) })
	ext.RegisterInstalledDiskCache(nil)
	if Store() != nil {
		t.Fatal("no store registered")
	}
	ext.RegisterInstalledDiskCache(stub{})
	if Store() == nil {
		t.Fatal("registered store must be returned")
	}
	t.Setenv("FENPOD_INSTALLED_DISK_CACHE", "0")
	if Store() != nil {
		t.Fatal("FENPOD_INSTALLED_DISK_CACHE=0 must switch the store off")
	}
}

type stub struct{}

func (stub) Restore(ext.InstalledDiskRequest) (bool, string, error) { return false, "", nil }
func (stub) Wanted(ext.InstalledDiskRequest) bool                   { return false }
func (stub) Save(ext.InstalledDiskRequest) (string, error)          { return "", nil }
