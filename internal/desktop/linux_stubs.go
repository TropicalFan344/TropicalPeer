//go:build !linux || android

package desktop

import "errors"

// What only Linux needs; the callers ask for the system first or can do
// without.

func revealLinux(string) error { return errors.ErrUnsupported }
func xdgOpen(string) error     { return errors.ErrUnsupported }

// PresentWindow is Linux only: elsewhere Wails brings the window forward.
func PresentWindow(string) {}

// PassOnActivation and ActivationToken are Linux only, for Wayland.
func PassOnActivation()               {}
func ActivationToken([]string) string { return "" }

// AddLauncher is Linux only: other systems find the app by themselves.
func AddLauncher([]byte) {}
