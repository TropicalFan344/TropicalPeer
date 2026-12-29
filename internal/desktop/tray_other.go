//go:build !windows && !darwin && (!linux || android)

package desktop

// The tray is only wired up on Windows, macOS and Linux.

func StartTray(icon []byte, labels TrayLabels, open, quit func()) {}
func SetTrayLabels(labels TrayLabels)                             {}
func StopTray()                                                   {}
