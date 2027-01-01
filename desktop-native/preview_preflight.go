//go:build !js

package main

import (
	"errors"
	"io"
	"path/filepath"
	"strings"
)

const (
	toriPreviewPreflightFlag            = "--tori-preview-preflight"
	toriPreviewLegacySelfTestFlag       = "--self-test"
	toriPreviewVirtualDisplayHelperFlag = "--virtual-display-helper"
	toriPreviewVirtualDisplayProbeFlag  = "--virtual-display-probe"

	toriPreviewPreflightUsage       = "Tori preview preflight: use --tori-preview-preflight ABS_EMPTY_DIR as the only arguments. Main launch skipped."
	toriPreviewLegacySelfTestDenied = "Tori source preview: legacy --self-test is disabled. Main launch skipped."
	toriPreviewVirtualDisplayDenied = "Tori source preview: legacy virtual-display helpers are disabled. Main launch skipped."
	toriPreviewPreflightOK          = "Tori preview preflight: directory checks passed; main launch skipped; this is not runtime isolation."
)

var (
	errToriPreviewOverride    = errors.New("unset inherited ALMA_* and TORI_* environment overrides")
	errToriPreviewPath        = errors.New("provide an absolute, clean, non-root directory path")
	errToriPreviewHome        = errors.New("cannot establish a valid home path")
	errToriPreviewLegacy      = errors.New("home and legacy Alma directories are not eligible")
	errToriPreviewUnsupported = errors.New("directory checks are supported on Linux only")
	errToriPreviewDirectory   = errors.New("all path components must be existing nonsymlink directories")
	errToriPreviewPrivate     = errors.New("directory must be owned by the effective user with exact mode 0700")
	errToriPreviewEmpty       = errors.New("directory must be empty and readable")
)

// toriPreviewPreflightDispatch is an early, read-only diagnostic, not an
// isolation token or approval for a later launch. The real main imports app
// packages which initialize before main starts; this function makes no
// guarantee about those initializers. Its own dependencies are stdlib only.
// Return handled=true for all recognized (including malformed) command forms
// so the caller always exits without executing the rest of main.
func toriPreviewPreflightDispatch(args []string, environ func() []string, userHome func() (string, error), stdout, stderr io.Writer) (handled bool, exitCode int) {
	var requested bool
	for _, arg := range args {
		if toriPreviewFlag(arg, toriPreviewLegacySelfTestFlag) {
			_, _ = io.WriteString(stderr, toriPreviewLegacySelfTestDenied+"\n")
			return true, 2
		}
		// Do not let inherited display-helper arguments reach data-root,
		// UI, or native display APIs while the independent stage is blocked.
		if toriPreviewFlag(arg, toriPreviewVirtualDisplayHelperFlag) || toriPreviewFlag(arg, toriPreviewVirtualDisplayProbeFlag) {
			_, _ = io.WriteString(stderr, toriPreviewVirtualDisplayDenied+"\n")
			return true, 2
		}
		requested = requested || toriPreviewFlag(arg, toriPreviewPreflightFlag)
	}
	if !requested {
		return false, 0
	}
	if len(args) != 2 || args[0] != toriPreviewPreflightFlag {
		_, _ = io.WriteString(stderr, toriPreviewPreflightUsage+"\n")
		return true, 2
	}
	if err := toriPreviewPreflight(args[1], environ, userHome); err != nil {
		// Only static errors defined here are emitted. Never disclose paths,
		// inherited variable values, directory entries, or underlying errors.
		_, _ = io.WriteString(stderr, "Tori preview preflight: "+err.Error()+". Main launch skipped.\n")
		return true, 2
	}
	success := toriPreviewPreflightOK + "\n"
	if n, err := io.WriteString(stdout, success); err != nil || n != len(success) {
		return true, 2
	}
	return true, 0
}

// toriPreviewNativeLaunchGate enforces the documented source-only preview
// limitation before main can prepare a writable Tori directory. This is not
// a permanent production policy or an environment/flag-based release switch.
// A separately reviewed native installer must supply verified target-bound
// installed identity, complete backend payload and same-instance runtime
// admission before replacing this refusal. It does not attest to any
// imported package initializers that may run before main.
func toriPreviewNativeLaunchGate(stderr io.Writer) int {
	_, _ = io.WriteString(stderr, "Tori source preview: complete independent native backend unavailable. Main launch skipped.\n")
	return 2
}

func toriPreviewFlag(arg, flag string) bool {
	return arg == flag || strings.HasPrefix(arg, flag+"=")
}

func toriPreviewPreflight(dir string, environ func() []string, userHome func() (string, error)) error {
	// No override is useful to a read-only check. Reject even empty settings,
	// and keep the rule conservative across hosts with case-folded keys.
	for _, entry := range environ() {
		key, _, _ := strings.Cut(entry, "=")
		key = strings.ToUpper(key)
		if strings.HasPrefix(key, "ALMA_") || strings.HasPrefix(key, "TORI_") {
			return errToriPreviewOverride
		}
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || dir == string(filepath.Separator) || strings.ContainsRune(dir, '\x00') {
		return errToriPreviewPath
	}
	home, err := userHome()
	if err != nil || home == "" || !filepath.IsAbs(home) {
		return errToriPreviewHome
	}
	home = filepath.Clean(home)
	if dir == home || strings.HasPrefix(home, dir+string(filepath.Separator)) {
		return errToriPreviewLegacy
	}
	// These names cover the legacy Alma roots but are deliberately broad:
	// never accept an empty legacy directory, nor anything nested under it.
	for _, component := range strings.Split(dir, string(filepath.Separator)) {
		switch strings.ToLower(component) {
		case "alma", ".alma":
			return errToriPreviewLegacy
		}
	}
	return toriPreviewInspectDirectory(dir)
}
