package main

import (
	"errors"
	"flag"
	"strings"
)

// Source preview permits only the existing web build and its version metadata.
// Explicit native, release, signing, verification and other flags are denied
// even when their values are empty or false. A future flag is denied by default.
// This is a command-mode boundary, not filesystem or runtime isolation.
func toriPreviewPackGuard(flags *flag.FlagSet, webOnly string) error {
	const denied = "Tori source preview: only -web-only DIR with optional -repo and -version is allowed; package, release, signing and update feeds disabled until independently reviewed"
	if !flags.Parsed() || strings.TrimSpace(webOnly) == "" || flags.NArg() != 0 {
		return errors.New(denied)
	}
	explicitWeb, allowed := false, true
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "web-only":
			explicitWeb = true
		case "repo", "version":
		default:
			allowed = false
		}
	})
	if !explicitWeb || !allowed {
		return errors.New(denied)
	}
	return nil
}

// The retained takeover hooks belong to Alma only. Even without takeover,
// their NSIS include still registers and removes Alma's Explorer integration
// and may uninstall AlmaScreen. Never attach them to Tori (including the
// former com.toris.tori metadata). This identity check does not authorize
// any current native packaging; toriPreviewPackGuard still denies it.
func legacyInstallerIdentityGuard(identifier string) error {
	if identifier != "com.yetone.alma" {
		return errors.New("legacy Alma installer hooks require the exact upstream identity; Tori requires a separate reviewed installer")
	}
	return nil
}
