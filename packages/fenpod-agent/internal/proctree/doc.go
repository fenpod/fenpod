// Package proctree ends a process together with everything it started.
//
// A package manager starts the vendor's installer as a child. Killing only the
// package manager leaves that installer running, so a timed-out or cancelled
// step would still hold files and locks in the guest.
package proctree
