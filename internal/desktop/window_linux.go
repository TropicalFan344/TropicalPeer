//go:build !android

package desktop

/*
#cgo pkg-config: gtk+-3.0
#include <stdlib.h>
#include <gtk/gtk.h>

extern void windowClosed(void);

// The app's window. Set and used on GTK's thread only; the two states are
// copied out so that any thread can read them without waiting for GTK.
static GtkWindow *appWindow;
static gint isActive, isVisible;

static void stateChanged(GObject *w, GParamSpec *spec, gpointer data) {
	g_atomic_int_set(&isActive, gtk_window_is_active(GTK_WINDOW(w)));
	g_atomic_int_set(&isVisible, gtk_widget_get_visible(GTK_WIDGET(w)));
}

static gboolean closePressed(GtkWidget *w, GdkEvent *event, gpointer data) {
	windowClosed();
	return TRUE; // windowClosed decides what happens
}

static gboolean findWindow(gpointer data) {
	GList *all = gtk_window_list_toplevels();
	for (GList *l = all; l && !appWindow; l = l->next) {
		GtkWindow *w = GTK_WINDOW(l->data);
		if (gtk_window_get_window_type(w) == GTK_WINDOW_TOPLEVEL && !gtk_window_get_transient_for(w)) appWindow = w;
	}
	g_list_free(all);
	if (!appWindow) return G_SOURCE_REMOVE;
	g_object_add_weak_pointer(G_OBJECT(appWindow), (gpointer *)&appWindow);
	g_signal_connect(appWindow, "notify::is-active", G_CALLBACK(stateChanged), NULL);
	g_signal_connect(appWindow, "notify::visible", G_CALLBACK(stateChanged), NULL);
	stateChanged(G_OBJECT(appWindow), NULL, NULL);
	// Wails hides the window when it's closed (HideWindowOnClose). Here
	// that depends on there being a tray to bring it back from.
	g_signal_handlers_disconnect_by_func(appWindow, gtk_widget_hide_on_delete, NULL);
	g_signal_connect(appWindow, "delete-event", G_CALLBACK(closePressed), NULL);
	return G_SOURCE_REMOVE;
}

static gboolean hideWindow(gpointer data) {
	if (appWindow) gtk_widget_hide(GTK_WIDGET(appWindow));
	return G_SOURCE_REMOVE;
}

static gboolean wantAttention(gpointer data) {
	if (appWindow && !gtk_window_is_active(appWindow)) gtk_window_set_urgency_hint(appWindow, TRUE);
	return G_SOURCE_REMOVE;
}

static gboolean presentWindow(gpointer token) {
	if (appWindow) {
		gtk_window_set_urgency_hint(appWindow, FALSE);
		gtk_widget_show(GTK_WIDGET(appWindow));
		gtk_window_deiconify(appWindow);
		if (*(char *)token) gtk_window_set_startup_id(appWindow, token);
		gtk_window_present(appWindow);
	}
	free(token);
	return G_SOURCE_REMOVE;
}

static void watchWindow(void) { g_idle_add(findWindow, NULL); }
static void hideSoon(void) { g_idle_add(hideWindow, NULL); }
static void attentionSoon(void) { g_idle_add(wantAttention, NULL); }
static void presentSoon(char *token) { g_idle_add(presentWindow, token); }
static int windowActive(void) { return g_atomic_int_get(&isActive); }
static int windowVisible(void) { return g_atomic_int_get(&isVisible); }
*/
import "C"

import (
	"log"

	"github.com/godbus/dbus/v5"
)

var trayH trayHandlers

// trayPlatform takes over what closing the window does, and reports whether
// a tray icon can be offered at all.
func trayPlatform(h trayHandlers) bool {
	trayH = h
	C.watchWindow()
	if _, err := dbus.SessionBus(); err != nil {
		log.Printf("tray: %v", err)
		return false
	}
	return true
}

// windowClosed runs when the window's close button is pressed. It hides the
// window like on other systems, unless this desktop shows no tray icons
// (GNOME without the AppIndicator extension): the app would then run on with
// nothing on screen to open or quit it, so it quits.
//
//export windowClosed
func windowClosed() {
	go func() {
		if trayShown() {
			C.hideSoon()
		} else {
			trayH.quit()
		}
	}()
}

// trayShown reports whether something on this desktop displays tray icons.
func trayShown() bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	v, err := conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher").
		GetProperty("org.kde.StatusNotifierWatcher.IsStatusNotifierHostRegistered")
	if err != nil {
		return false
	}
	shown, _ := v.Value().(bool)
	return shown
}

// FlashWindow marks the window as wanting attention. Only X11 desktops show
// it; on Wayland the notification does the job.
func FlashWindow() { C.attentionSoon() }

// WindowHidden reports whether the app's window is closed to the tray.
func WindowHidden() bool { return C.windowVisible() == 0 }

// AppInFront reports whether the app's window is the one in use.
func AppInFront() bool { return C.windowActive() != 0 }

// PresentWindow brings the window forward. Wayland only lets an app do that
// with a token from the click that asked for it; pass "" without one.
func PresentWindow(token string) { C.presentSoon(C.CString(token)) }
