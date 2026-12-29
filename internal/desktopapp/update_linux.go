//go:build !android

package desktopapp

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"TropicalPeer/internal/desktop"
)

// desktopUpdater replaces the AppImage this copy runs from. The running one
// stays mounted from the old file until it quits. A copy installed as a
// system package only says that there's a new version: replacing it is up to
// the package manager.
type desktopUpdater struct{ app *App }

func (u desktopUpdater) AssetName(version string) string {
	if runtime.GOARCH != "amd64" { // releases ship an x64 build only
		return ""
	}
	if desktop.AppImage() == "" && !fromPackage() {
		return "" // a build run from its folder (e.g. wails dev)
	}
	return fmt.Sprintf("TropicalPeer-%s.AppImage", version)
}

func (u desktopUpdater) Dir() string { return filepath.Join(u.app.dataDir, "updates") }

func (u desktopUpdater) InstallOnQuit() bool { return true }

func (u desktopUpdater) CantInstallHere() string {
	image := desktop.AppImage()
	switch {
	case image == "":
		return "update.newPackage"
	case !writableDir(filepath.Dir(image)):
		return "update.folderReadOnly"
	}
	return ""
}

func (u desktopUpdater) Install(path string) error {
	image := desktop.AppImage()
	if image == "" {
		return errors.New("not running from an AppImage")
	}
	// Next to the old one first: the last step is then a rename, which
	// leaves either version whole, never half of one.
	fresh := image + ".new"
	os.Remove(fresh)
	if err := moveFile(path, fresh); err != nil {
		return err
	}
	if err := os.Chmod(fresh, 0o755); err != nil {
		os.Remove(fresh)
		return err
	}
	if err := os.Rename(fresh, image); err != nil {
		os.Remove(fresh)
		return err
	}
	return nil
}

func (u desktopUpdater) Relaunch() error {
	image := desktop.AppImage()
	if image == "" {
		return errors.New("not running from an AppImage")
	}
	// The new copy waits for this one to exit (see waitForExit): until
	// then this process holds the single-instance lock.
	cmd := exec.Command(image, afterUpdateFlag, strconv.Itoa(os.Getpid()))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // outlives this process
	if err := cmd.Start(); err != nil {
		return err
	}
	wruntime.Quit(u.app.ctx)
	return nil
}

// fromPackage reports whether this copy belongs to a system package.
func fromPackage() bool {
	exe, err := runningExe()
	return err == nil && strings.HasPrefix(exe, "/usr/") && !strings.HasPrefix(exe, "/usr/local/")
}

func cleanUpAfterUpdate(dataDir string) {
	if image := desktop.AppImage(); image != "" {
		os.Remove(image + ".new")
	}
	cleanUpDownloads(filepath.Join(dataDir, "updates"))
}

func waitForExit(pid int) {
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if syscall.Kill(pid, 0) != nil {
			return
		}
	}
}
