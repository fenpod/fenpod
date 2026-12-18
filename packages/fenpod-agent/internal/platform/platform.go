// Package platform implements guest-host OS integration for the Fenpod agent.
//
// OS separation:
//   - Files without build tags define shared types and contracts.
//   - *_windows.go files implement Windows guest operations.
//   - *_other.go files return ospolicy.ErrUnsupported for dev/CI builds.
//
// Guest tuning (virtio, RDP, agent, qemu-ga) lives in guestprovision.
// Reboot scheduling lives in reboot.
// Task allow-lists live in taskpolicy.
package platform

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"

const TargetGuestOS = ospolicy.TargetGuestOS

var ErrUnsupported = ospolicy.ErrUnsupported
