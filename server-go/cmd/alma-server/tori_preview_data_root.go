package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var errToriPreviewDataRoot = errors.New("Tori source preview: unsafe or unavailable data directory")

// The only accepted root is the clean, absolute platform config directory
// plus Tori. Overrides are compatibility inputs, not permission to select a
// different directory. Inspect existing path components without following
// symlinks before creating the private root, then inspect again. This is a
// startup check, not a filesystem sandbox: it cannot exclude later swaps,
// mount aliases or links to individual files inside the root.
func toriPreviewResolveDataRoot(configDir func() (string, error), overrides ...string) (string, error) {
	base, err := configDir()
	if err != nil || !toriPreviewSafeRootPath(base) {
		return "", errToriPreviewDataRoot
	}
	root := filepath.Join(base, "Tori")
	for _, supplied := range overrides {
		if supplied != "" && supplied != root {
			return "", errToriPreviewDataRoot
		}
	}
	if err := toriPreviewCheckRoot(root, true); err != nil {
		return "", errToriPreviewDataRoot
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", errToriPreviewDataRoot
	}
	if err := toriPreviewCheckRoot(root, false); err != nil {
		return "", errToriPreviewDataRoot
	}
	return root, nil
}

func toriPreviewSafeRootPath(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.IndexFunc(path, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
		return false
	}
	if runtime.GOOS != "windows" && strings.ContainsRune(path, '\\') {
		return false
	}
	volume := filepath.VolumeName(path)
	root := volume + string(filepath.Separator)
	if path == root {
		return false
	}
	if runtime.GOOS == "windows" {
		// A drive-rooted local spelling only. Do not accept UNC, device,
		// volume-GUID, rooted-relative or drive-relative inputs.
		if len(volume) != 2 || volume[1] != ':' || !((volume[0] >= 'A' && volume[0] <= 'Z') || (volume[0] >= 'a' && volume[0] <= 'z')) {
			return false
		}
	}
	for _, component := range strings.Split(strings.TrimPrefix(path, root), string(filepath.Separator)) {
		switch strings.ToLower(component) {
		case "", ".", "..", "alma", ".alma", "alma-native", "com.yetone.alma":
			return false
		}
		if runtime.GOOS == "windows" && (!filepath.IsLocal(component) || strings.ContainsAny(component, `<>:"/\|?*~`) || strings.TrimRight(component, ". ") != component) {
			return false
		}
	}
	return true
}

func toriPreviewCheckRoot(root string, allowMissing bool) error {
	if !toriPreviewSafeRootPath(root) || filepath.Base(root) != "Tori" {
		return errToriPreviewDataRoot
	}
	volumeRoot := filepath.VolumeName(root) + string(filepath.Separator)
	prefix := volumeRoot
	for _, component := range strings.Split(strings.TrimPrefix(root, volumeRoot), string(filepath.Separator)) {
		prefix = filepath.Join(prefix, component)
		info, err := os.Lstat(prefix)
		if allowMissing && os.IsNotExist(err) {
			// Remaining components do not exist yet, so they cannot
			// currently be a symlink or reparse point.
			return nil
		}
		if err != nil || !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !toriPreviewOrdinaryDirectory(prefix, info) {
			return errToriPreviewDataRoot
		}
		if prefix == root && !toriPreviewPrivateRoot(info) {
			return errToriPreviewDataRoot
		}
	}
	return nil
}

var toriPreviewRootEnvKeys = []string{"TORI_DATA_DIR", "ALMA_DATA_DIR", "ALMA_USER_DATA_DIR"}

func toriPreviewRootEnvKey(key string) bool {
	for _, recognized := range toriPreviewRootEnvKeys {
		if strings.EqualFold(key, recognized) {
			return true
		}
	}
	return false
}

// Inspect all spellings and values before normalization. The child can run
// on Windows where environment names are case-insensitive, and mixed-case
// keys must not bypass validation even on POSIX.
func toriPreviewDataRootEnvValues(env []string) (values []string) {
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if ok && toriPreviewRootEnvKey(key) {
			values = append(values, value)
		}
	}
	return values
}

// Publish one validated path for the process and the child. The legacy
// variables remain internal compatibility names; many inherited code paths
// would otherwise fall back to Alma's own config or data directory. Clear
// all case variants before publishing the three canonical names.
func toriPreviewSetDataRoot(root string, env []string, unsetenv func(string) error, setenv func(string, string) error) bool {
	for _, entry := range env {
		key, _, ok := strings.Cut(entry, "=")
		if ok && toriPreviewRootEnvKey(key) && unsetenv(key) != nil {
			return false
		}
	}
	for _, key := range toriPreviewRootEnvKeys {
		if setenv(key, root) != nil {
			return false
		}
	}
	return true
}

// The preview can answer informational commands without consulting any
// legacy Node executable or data directory. A source build without a stamped
// version has only the explicit "dev" label, not a release version.
func toriPreviewInformationalOutput(command, version string) (string, bool) {
	switch command {
	case "help":
		return "Tori source preview: --help, --version, --build-version. Serve is disabled until the independent Go and Node stage is verified; EXACT_TORI_CONFIG_DIRECTORY is the future data-root constraint. Remote pairing, update, daemon and dispatch commands are disabled.", true
	case "version", "build-version":
		if version = strings.TrimSpace(version); version == "" {
			version = "dev"
		}
		return version, true
	default:
		return "", false
	}
}

// A private Go-only component is not a launchable backend. Do not accept
// any environment token, marker or legacy Node path as stage authorization.
func toriPreviewServeGate() error {
	return errors.New("Tori source preview: independent Go and Node backend stage is not verified; serve disabled")
}

// The review-only launch evidence cannot authorize a child, and the staged
// executable/script plus complete dependency/runtime verification do not
// exist yet. No environment, cwd, sibling file or PATH fallback is allowed.
func toriPreviewChildTargets() (string, string, error) {
	return "", "", errors.New("Tori source preview: independent reviewed Node launch provider unavailable")
}
