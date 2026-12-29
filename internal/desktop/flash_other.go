//go:build !windows && !darwin && (!linux || android)

package desktop

// FlashWindow is a no-op where no taskbar-attention API is wired up yet.
func FlashWindow() {}

func WindowHidden() bool { return false }

func AppInFront() bool { return false }
