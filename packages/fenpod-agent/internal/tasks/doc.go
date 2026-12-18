// Package tasks implements the agent task executor and HTTP task API handlers.
//
// OS separation:
//   - handlers.go registers tasks and implements cross-platform handlers.
//   - handlers_windows.go / handlers_other.go provide platform hook implementations.
//   - Windows-only handlers delegate to guestprovision where possible.
package tasks
