// Package setup inspects guest install/bootstrap state and runs SetupComplete orchestration.
//
// OS separation:
//   - Cross-platform state inspection lives in untagged files (state.go, handoff.go).
//   - Windows SetupComplete orchestration is in setupcomplete_windows.go.
//   - Guest tuning (virtio, RDP, agent) is delegated to guestprovision.
//   - Reboot scheduling uses reboot (not platform) to avoid import cycles.
package setup
