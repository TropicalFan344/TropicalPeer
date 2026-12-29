//go:build !android

package desktop

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// AppImage is the .AppImage file this copy runs from, or "".
func AppImage() string {
	image, dir := os.Getenv("APPIMAGE"), os.Getenv("APPDIR")
	exe, err := os.Executable()
	// Both are inherited by whatever an AppImage starts, so only believe
	// them when this program lies inside the mounted image.
	if image == "" || dir == "" || err != nil || !strings.HasPrefix(exe, dir+"/") {
		return ""
	}
	return image
}

// AddLauncher puts an app that runs from an AppImage in the applications
// menu. Wayland desktops also take the window's icon from there, and the
// name on its notifications. A package brings its own entry.
//
// Should the AppImage be deleted, TryExec makes the entry disappear.
func AddLauncher(icon []byte) {
	image := AppImage()
	if image == "" {
		return
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		data = filepath.Join(home, ".local", "share")
	}
	iconFile := filepath.Join(data, "icons", "hicolor", "256x256", "apps", AppID+".png")
	entry := launcherEntry(image)
	for path, content := range map[string][]byte{
		iconFile: icon,
		filepath.Join(data, "applications", AppID+".desktop"): []byte(entry),
	} {
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, content) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			log.Printf("launcher: %v", err)
			return
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			log.Printf("launcher: %v", err)
			return
		}
	}
}

// launcherEntry matches build/linux/app.tropicalpeer.desktop, but starts
// the AppImage at image.
func launcherEntry(image string) string {
	// Escaped twice: once for the quoted argument, once for the file.
	quoted := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(image)
	return `[Desktop Entry]
Type=Application
Name=TropicalPeer
Comment=Peer-to-peer file drop
Exec="` + quoted + `"
TryExec=` + strings.ReplaceAll(image, `\`, `\\`) + `
Icon=` + AppID + `
Terminal=false
Categories=Network;FileTransfer;
StartupWMClass=` + AppID + `
`
}
