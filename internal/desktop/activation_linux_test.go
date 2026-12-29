//go:build !android

package desktop

import (
	"os"
	"testing"
)

func TestActivationTokenReachesRunningCopy(t *testing.T) {
	args := os.Args
	defer func() { os.Args = args }()
	for _, c := range []struct{ wayland, x11, want string }{
		{"way-1", "x-1", "way-1"},
		{"", "x-1", "x-1"},
		{"", "", ""},
	} {
		os.Args = []string{"tropicalpeer"}
		t.Setenv("XDG_ACTIVATION_TOKEN", c.wayland)
		t.Setenv("DESKTOP_STARTUP_ID", c.x11)
		PassOnActivation()
		if got := ActivationToken(os.Args[1:]); got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}
