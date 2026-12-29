//go:build !android

package desktopapp

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"

	"TropicalPeer/internal/desktop"
)

// Linux notifications, straight over D-Bus to whatever the desktop uses to
// show them. Not through Wails' own: those can't pass on the token that
// lets a click bring the window forward on Wayland.

const (
	notifyName  = "org.freedesktop.Notifications"
	notifyPath  = "/org/freedesktop/Notifications"
	defaultNote = "default" // the action a click on the notification itself sends
)

var linuxNotes struct {
	mu     sync.Mutex
	conn   *dbus.Conn // nil: notifications aren't available
	icon   string
	markup bool              // the body is read as markup, so it needs escaping
	shown  map[string]uint32 // our note IDs to the desktop's
}

func (a *App) initNotes() {
	n := &linuxNotes
	n.mu.Lock()
	defer n.mu.Unlock()
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		log.Printf("notifications: %v", err)
		return
	}
	signals := make(chan *dbus.Signal, 16)
	conn.Signal(signals)
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(notifyName), dbus.WithMatchObjectPath(notifyPath)); err != nil {
		log.Printf("notifications: %v", err)
		conn.Close()
		return
	}
	var caps []string
	if err := conn.Object(notifyName, notifyPath).Call(notifyName+".GetCapabilities", 0).Store(&caps); err != nil {
		log.Printf("notifications: %v", err) // may still start later
	}
	n.markup = slices.Contains(caps, "body-markup")
	n.shown = map[string]uint32{}
	if dir, err := os.UserCacheDir(); err == nil {
		icon := filepath.Join(dir, "TropicalPeer", "notification.png")
		if os.MkdirAll(filepath.Dir(icon), 0o755) == nil && os.WriteFile(icon, a.icons.Toast, 0o644) == nil {
			n.icon = icon
		}
	}
	n.conn = conn
	go a.noteSignals(signals)
}

// noteSignals passes on clicks. The desktop reports them to every app, so
// those on other apps' notifications are skipped.
func (a *App) noteSignals(signals <-chan *dbus.Signal) {
	tokens := map[uint32]string{} // sent just before the click they belong to
	for s := range signals {
		if len(s.Body) < 2 {
			continue
		}
		num, _ := s.Body[0].(uint32)
		id, ours := noteWithNumber(num)
		if !ours {
			continue
		}
		switch s.Name {
		case notifyName + ".ActivationToken":
			tokens[num], _ = s.Body[1].(string)
		case notifyName + ".ActionInvoked":
			action, _ := s.Body[1].(string)
			if action == defaultNote {
				action = ""
			}
			token := tokens[num]
			delete(tokens, num)
			go func() {
				if noteOpensApp(id, action) {
					desktop.PresentWindow(token)
				} else {
					a.onNote(id, action)
				}
			}()
		case notifyName + ".NotificationClosed":
			delete(tokens, num)
			linuxNotes.mu.Lock()
			if linuxNotes.shown[id] == num {
				delete(linuxNotes.shown, id)
			}
			linuxNotes.mu.Unlock()
		}
	}
}

// noteOpensApp reports whether onNote would answer this click by showing
// the window.
func noteOpensApp(id, action string) bool {
	return action == "" && !strings.HasPrefix(id, "received:")
}

func noteWithNumber(num uint32) (string, bool) {
	linuxNotes.mu.Lock()
	defer linuxNotes.mu.Unlock()
	for id, n := range linuxNotes.shown {
		if n == num {
			return id, true
		}
	}
	return "", false
}

func (a *App) sendNote(n note) error {
	l := &linuxNotes
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn == nil {
		return errors.New("notifications aren't available")
	}
	body := n.body
	if l.markup {
		body = escapeMarkup(body)
	}
	actions := []string{defaultNote, a.core.T("tray.open")}
	for _, act := range n.actions {
		actions = append(actions, act.id, act.title)
	}
	expire := int32(-1) // up to the desktop
	if strings.HasPrefix(n.id, "offer:") {
		expire = 0 // an offer waits for an answer; removeNote takes it back
	}
	hints := map[string]dbus.Variant{"desktop-entry": dbus.MakeVariant(desktop.AppID)}
	var num uint32
	err := l.conn.Object(notifyName, notifyPath).Call(notifyName+".Notify", 0,
		"TropicalPeer", l.shown[n.id], l.icon, n.title, body, actions, hints, expire).Store(&num)
	if err != nil {
		return err
	}
	l.shown[n.id] = num
	return nil
}

func (a *App) removeNote(id string) {
	l := &linuxNotes
	l.mu.Lock()
	defer l.mu.Unlock()
	num, ok := l.shown[id]
	if !ok || l.conn == nil {
		return
	}
	delete(l.shown, id)
	l.conn.Object(notifyName, notifyPath).Call(notifyName+".CloseNotification", dbus.FlagNoReplyExpected, num)
}

// notesLanguageChanged: each notification carries its own button labels.
func (a *App) notesLanguageChanged() {}

// escapeMarkup keeps names and notes from being read as formatting. Only
// these three: GNOME shows other entities as they are written.
func escapeMarkup(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
