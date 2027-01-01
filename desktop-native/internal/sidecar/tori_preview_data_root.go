package sidecar

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
)

var (
	errPreviewRootPath     = errors.New("Tori source preview: invalid user configuration root")
	errPreviewRootOverride = errors.New("Tori source preview: custom data directory override is disabled")
	errPreviewRootUnsafe   = errors.New("Tori source preview: data root must be a nonsymlink directory path")
	errPreviewRootPrivate  = errors.New("Tori source preview: data root must be private to the current user")
	errPreviewRootLogs     = errors.New("Tori source preview: existing native log targets must be regular files in a nonsymlink directory")
	// Set only by the GUI bootstrap. Keep later app path getters on that
	// exact root, even if an environment variable changes while running.
	// Returning an empty path from those getters can activate old fallbacks.
	previewPreparedDir atomic.Pointer[string]
)

var previewRootKeys = [...]string{"TORI_DATA_DIR", "ALMA_DATA_DIR", "ALMA_USER_DATA_DIR"}
var previewRootAnchors = [...]string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"}

func previewRootKey(key string) bool {
	for _, candidate := range previewRootKeys {
		if strings.EqualFold(key, candidate) {
			return true
		}
	}
	return false
}

func previewRootAnchor(key string) bool {
	for _, candidate := range previewRootAnchors {
		if strings.EqualFold(key, candidate) {
			return true
		}
	}
	return false
}

// expectedPreviewDataDir has the same config-directory convention in the
// desktop, Go backend and headless Node backend. Do not use XDG_DATA_HOME,
// a cwd-relative path, or an inherited Alma data directory as a fallback.
func expectedPreviewDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(base) || filepath.Clean(base) != base ||
		filepath.Dir(base) == base || strings.ContainsFunc(base, func(c rune) bool { return c < 0x20 || c == 0x7f }) ||
		(runtime.GOOS != "windows" && strings.ContainsRune(base, '\\')) {
		return "", errPreviewRootPath
	}
	volume := filepath.VolumeName(base)
	if runtime.GOOS == "windows" {
		// Reject UNC, device namespaces and ambiguous DOS path spellings.
		// This preview intentionally permits a clean, local drive path only.
		if len(volume) != 2 || volume[1] != ':' ||
			!(volume[0] >= 'A' && volume[0] <= 'Z' || volume[0] >= 'a' && volume[0] <= 'z') {
			return "", errPreviewRootPath
		}
	}
	for _, component := range strings.Split(filepath.ToSlash(base[len(volume):]), "/") {
		switch strings.ToLower(component) {
		case "alma", ".alma", "alma-native", "com.yetone.alma":
			return "", errPreviewRootPath
		}
		if runtime.GOOS == "windows" && component != "" &&
			(!filepath.IsLocal(component) || strings.ContainsAny(component, `~:<>"|?*`) ||
				strings.HasSuffix(component, ".") || strings.HasSuffix(component, " ")) {
			return "", errPreviewRootPath
		}
	}
	return filepath.Join(base, "Tori"), nil
}

// previewDataDir validates the selected root before any resolver or I/O.
// A missing root is allowed here for first launch; no directories are made.
// Validation is a snapshot, not an OS containment or anti-rename guarantee.
// It does not validate every descendant of an existing Tori directory.
func previewDataDir(explicit string) (string, error) {
	dir, err := expectedPreviewDataDir()
	if err != nil {
		return "", err
	}
	if explicit != "" && explicit != dir {
		return "", errPreviewRootOverride
	}
	if pinned := previewPreparedDir.Load(); pinned != nil && *pinned != dir {
		return "", errPreviewRootOverride
	}
	for _, item := range os.Environ() {
		key, value, ok := strings.Cut(item, "=")
		if ok && previewRootKey(key) && value != "" && value != dir {
			return "", errPreviewRootOverride
		}
	}
	if err := inspectPreviewRoot(dir, false); err != nil {
		return "", err
	}
	return dir, nil
}

// Inspect existing directory components from the filesystem root downward
// without following links at each Lstat. With create=true, create any missing
// components one at a time and recheck them. Never chmod existing data.
// Pathname operations are not a race-proof sandbox (mounts, junction changes,
// hardlinks, and concurrent replacement outside these checks remain possible).
func inspectPreviewRoot(dir string, create bool) error {
	var components []string
	for path := dir; ; path = filepath.Dir(path) {
		components = append(components, path)
		if parent := filepath.Dir(path); parent == path {
			break
		}
	}
	for i := len(components) - 1; i >= 0; i-- {
		path := components[i]
		st, err := os.Lstat(path)
		if os.IsNotExist(err) {
			if !create {
				return nil // all remaining suffix components are absent
			}
			if err := os.Mkdir(path, 0o700); err != nil && !os.IsExist(err) {
				return errPreviewRootUnsafe
			}
			st, err = os.Lstat(path)
		}
		if err != nil || !st.IsDir() || !previewOrdinaryPath(st) {
			return errPreviewRootUnsafe
		}
		if i == 0 && !previewPrivateRoot(st) {
			return errPreviewRootPrivate
		}
	}
	return nil
}

// Check the finite set of startup log targets before main can append,
// truncate, or rotate them. This is deliberately not a scan of child data,
// nor a guarantee about files replaced after the check.
func inspectPreviewNativeLogs(dir string) error {
	logs := filepath.Join(dir, "logs")
	st, err := os.Lstat(logs)
	logsExist := !os.IsNotExist(err)
	if logsExist && (err != nil || !st.IsDir() || !previewOrdinaryPath(st)) {
		return errPreviewRootLogs
	}
	names := []string{filepath.Join(dir, "lifecycle.log"), filepath.Join(dir, "main-crash.log")}
	if logsExist {
		names = append(names, filepath.Join(logs, "native.log"))
	}
	// Match app.fa6LogKeep (9). Every rotation can be renamed, removed or
	// opened by the legacy rotation code.
	for n := 1; n <= 9; n++ {
		suffix := "." + strconv.Itoa(n)
		names = append(names, filepath.Join(dir, "main-crash.log"+suffix))
		if logsExist {
			names = append(names, filepath.Join(logs, "native.log"+suffix))
		}
	}
	for _, name := range names {
		st, err := os.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !st.Mode().IsRegular() || !previewOrdinaryPath(st) || !previewSingleFile(st) {
			return errPreviewRootLogs
		}
	}
	return nil
}

// PreparePreviewDataDir is the native-main startup gate. It uses static
// diagnostics only, creates the expected first-use directory (0700 on Unix),
// and pins all three internal compatibility environment keys before logs or
// the app can use them. Existing inherited mismatches are refused, not copied.
func PreparePreviewDataDir() error {
	dir, err := previewDataDir("")
	if err != nil {
		return err
	}
	if err := inspectPreviewNativeLogs(dir); err != nil {
		return err
	}
	if err := inspectPreviewRoot(dir, true); err != nil {
		return err
	}
	if err := inspectPreviewNativeLogs(dir); err != nil {
		return err
	}
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		if previewRootKey(key) {
			if err := os.Unsetenv(key); err != nil {
				return errPreviewRootOverride
			}
		}
	}
	for _, key := range previewRootKeys {
		if err := os.Setenv(key, dir); err != nil {
			return errPreviewRootOverride
		}
	}
	previewPreparedDir.Store(&dir)
	return nil
}
