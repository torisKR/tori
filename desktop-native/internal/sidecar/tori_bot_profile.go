package sidecar

import (
	"runtime"
	"strings"
)

// A Tori desktop-started preview backend defaults to eco. The backend's
// unset/default core profile remains balanced for callers outside this app.
// Respect explicit inherited, launch, or Options.Env settings, including
// an explicitly empty value; the backend validates the final value.
func previewBotProfileEnv(env []string) []string {
	return defaultToriBotProfile(env, runtime.GOOS == "windows")
}

func defaultToriBotProfile(env []string, windows bool) []string {
	const key = "TORI_BOT_PROFILE"
	for _, entry := range env {
		name, _, ok := strings.Cut(entry, "=")
		if ok && (name == key || (windows && strings.EqualFold(name, key))) {
			return env
		}
	}
	out := make([]string, len(env), len(env)+1)
	copy(out, env)
	return append(out, key+"=eco")
}
