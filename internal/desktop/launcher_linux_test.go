//go:build !android

package desktop

import (
	"os"
	"strings"
	"testing"
)

func TestLauncherEntry(t *testing.T) {
	for image, want := range map[string]string{
		"/home/me/My Apps/TropicalPeer.AppImage": `Exec="/home/me/My Apps/TropicalPeer.AppImage"`,
		"/home/me/100%/$x.AppImage":              `Exec="/home/me/100%%/\\$x.AppImage"`,
		`/home/me/a"b\c.AppImage`:                `Exec="/home/me/a\\"b\\\\c.AppImage"`,
		"/home/me/`x`.AppImage":                  "Exec=\"/home/me/\\\\`x\\\\`.AppImage\"",
	} {
		if entry := launcherEntry(image); !strings.Contains(entry, "\n"+want+"\n") {
			t.Errorf("%s: want %s in\n%s", image, want, entry)
		}
	}
}

// The AppImage's own entry and the package's differ only in what they start.
func TestLauncherEntryMatchesPackage(t *testing.T) {
	file, err := os.ReadFile("../../build/linux/" + AppID + ".desktop")
	if err != nil {
		t.Fatal(err)
	}
	strip := func(s string) (out []string) {
		for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
			if !strings.HasPrefix(l, "Exec=") && !strings.HasPrefix(l, "TryExec=") {
				out = append(out, l)
			}
		}
		return out
	}
	a, b := strip(string(file)), strip(launcherEntry("/x"))
	if strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Errorf("package entry:\n%s\nAppImage entry:\n%s", strings.Join(a, "\n"), strings.Join(b, "\n"))
	}
}

func TestAppImageOnlyWhenInside(t *testing.T) {
	t.Setenv("APPIMAGE", "/home/me/Other.AppImage")
	t.Setenv("APPDIR", "/tmp/.mount_Other")
	if got := AppImage(); got != "" {
		t.Errorf("started by another AppImage: got %q", got)
	}
}
