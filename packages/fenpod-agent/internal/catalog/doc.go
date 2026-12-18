// Package catalog loads provisioning plans and runs install provider steps.
//
// OS separation:
//   - plan.go, fetch.go, types.go are cross-platform.
//   - provider_*.go files with //go:build windows implement guest installers.
//   - provider_stub.go returns ospolicy.ErrUnsupported on other hosts.
package catalog
