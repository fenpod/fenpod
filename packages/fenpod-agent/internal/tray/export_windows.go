//go:build windows

package tray

import "golang.org/x/sys/windows"

// BuildStateIcons creates one tray icon per state; custom reports owned handles.
func BuildStateIcons() (icons map[IconKind]windows.Handle, custom bool) { return buildStateIcons() }

// DestroyStateIcons frees icons from BuildStateIcons.
func DestroyStateIcons(icons map[IconKind]windows.Handle) { destroyStateIcons(icons) }
