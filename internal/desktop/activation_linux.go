//go:build !android

package desktop

import (
	"os"
	"strings"
)

// activationArg carries an activation token to the copy already running.
const activationArg = "--activation-token="

// PassOnActivation adds the launcher's activation token to the arguments.
// When the app is opened again, Wails sends those to the running copy, and
// on Wayland only that token lets it bring its window forward. Call it
// before GTK starts, which takes the token out of the environment.
func PassOnActivation() {
	token := os.Getenv("XDG_ACTIVATION_TOKEN")
	if token == "" {
		token = os.Getenv("DESKTOP_STARTUP_ID")
	}
	if token != "" {
		os.Args = append(os.Args, activationArg+token)
	}
}

// ActivationToken finds the token PassOnActivation added, or "".
func ActivationToken(args []string) string {
	for _, a := range args {
		if token, ok := strings.CutPrefix(a, activationArg); ok {
			return token
		}
	}
	return ""
}
