//go:build !windows && !darwin && (!linux || android)

package main

var trayIcon []byte

var toastIcon []byte // Windows only
