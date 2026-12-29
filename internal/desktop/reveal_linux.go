//go:build !android

package desktop

import (
	"context"
	"net/url"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/godbus/dbus/v5"
)

// revealLinux asks the file manager to select path, which GNOME's, KDE's
// and most others can do; otherwise it opens the folder.
func revealLinux(path string) error {
	if conn, err := dbus.SessionBus(); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		uri := (&url.URL{Scheme: "file", Path: path}).String()
		err = conn.Object("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1").
			CallWithContext(ctx, "org.freedesktop.FileManager1.ShowItems", 0, []string{uri}, "").Err
		if err == nil {
			return nil
		}
	}
	return xdgOpen(filepath.Dir(path))
}

func xdgOpen(path string) error {
	cmd := exec.Command("xdg-open", path)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
