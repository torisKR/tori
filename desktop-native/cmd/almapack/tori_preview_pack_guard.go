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
