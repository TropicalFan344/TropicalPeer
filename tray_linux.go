//go:build !android

package main

import _ "embed"

//go:embed build/linux/tray.png
var trayIcon []byte

// toastIcon is shown on notifications, and by the launcher.
//
//go:embed build/linux/icon.png
var toastIcon []byte
