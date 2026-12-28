package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	syswindows "golang.org/x/sys/windows"
)

// addBackdrop puts Acrylic behind the window, for the sidebar to show through.
// Windows 11 22H2 is the first with it; before that the sidebar stays solid.
func addBackdrop(app *options.App) {
	if syswindows.RtlGetVersion().BuildNumber < 22621 {
		return
	}
	app.BackgroundColour = &options.RGBA{}
	app.Windows.WebviewIsTransparent = true
	app.Windows.WindowIsTranslucent = true
	app.Windows.BackdropType = windows.Acrylic
	// The page stays opaque unless told there is something behind it.
	app.OnDomReady = func(ctx context.Context) {
		wruntime.WindowExecJS(ctx, "document.documentElement.dataset.backdrop='acrylic'")
	}
}
