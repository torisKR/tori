package main

import "strings"

// This binary is a source-preview entrypoint regardless of the inherited
// marker or instance ID. Do not pass the original app's secure-store keys
// or identity to the Go server, the Node child or the help/version CLI.
func toriPreviewScrubSecureStoreEnv(env []string, unset func(string) error) bool {
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "ALMA_SAFE_STORAGE_KEY", "ALMA_SAFE_STORAGE_ELECTRON_KEY",
			"ALMA_SAFE_STORAGE_ELECTRON_CBC_KEY", "ALMA_KEYCHAIN_SERVICE",
			"ALMA_NATIVE_IDENTIFIER":
			if unset(key) != nil {
				return false
			}
		}
	}
	return true
}
