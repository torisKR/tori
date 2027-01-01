// Package main is the offline, blocked draft generator for the standalone
// Tori app; it does not invoke the inherited packager or produce installers.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type Draft struct {
	SchemaVersion     int             `json:"schema_version"`
	Status            string          `json:"status"`
	ReleaseReady      bool            `json:"release_ready"`
	Version           string          `json:"candidate_version"`
	Product           string          `json:"product_name"`
	InstalledIdentity string          `json:"installed_identity"`
	Platform          string          `json:"platform"`
	Architecture      string          `json:"architecture"`
	CandidateFilename string          `json:"candidate_filename"`
	ReservedURLScheme string          `json:"reserved_url_scheme"`
	Stage             StageDraft      `json:"stage_draft"`
	Operations        OperationPolicy `json:"operation_policy"`
	MacOS             *MacOSDraft     `json:"macos,omitempty"`
	Windows           *WindowsDraft   `json:"windows,omitempty"`
}

type StageDraft struct {
	Executable         string `json:"proposed_executable_path"`
	BackendDirectory   string `json:"proposed_backend_directory"`
	LayoutUnverified   bool   `json:"layout_unverified"`
	ActualStageCreated bool   `json:"actual_stage_created"`
}

type OperationPolicy struct {
	Packaging           bool   `json:"packaging_enabled"`
	Signing             bool   `json:"signing_enabled"`
	Publication         bool   `json:"publication_enabled"`
	LegacyMigration     bool   `json:"legacy_migration_enabled"`
	AutoUpdate          bool   `json:"auto_update_enabled"`
	UpdateFeed          string `json:"update_feed"`
	URLRegistration     bool   `json:"url_registration_enabled"`
	ServiceRegistration bool   `json:"service_registration_enabled"`
	InstallHooks        bool   `json:"install_hooks_enabled"`
	UninstallHooks      bool   `json:"uninstall_hooks_enabled"`
	PreserveUserData    bool   `json:"preserve_user_data_required"`
}

type MacOSDraft struct {
	BundleName      string `json:"bundle_name"`
	DataRoot        string `json:"data_root"`
	InstallLocation string `json:"proposed_install_location"`
	HomebrewToken   string `json:"proposed_homebrew_token"`
	InfoPlistPath   string `json:"proposed_info_plist_path"`
	InfoPlistDraft  string `json:"info_plist_draft"`
}

type WindowsDraft struct {
	WinGetID                 string `json:"proposed_winget_id"`
	InstallRoot              string `json:"proposed_install_root"`
	DataRoot                 string `json:"data_root"`
	RequestExecutionLevel    string `json:"request_execution_level"`
	RegistryHive             string `json:"registry_hive"`
	ProductRegistryKey       string `json:"product_registry_key"`
	UninstallRegistryKey     string `json:"uninstall_registry_key"`
	AppUserModelID           string `json:"proposed_app_user_model_id"`
	UninstallerName          string `json:"proposed_uninstaller_name"`
	ReservedServiceName      string `json:"reserved_service_name"`
	NSISIdentityIncludeDraft string `json:"noncompilable_nsis_identity_include_draft"`
}

const (
	productName    = "Tori"
	appIdentity    = "com.toris.tori.native"
	reservedScheme = "toriskr-tori"
)

// A stable numeric candidate version only. Keep every component in the
// 16-bit Windows version-resource range. Platform-specific acceptance is
// still unverified (including Apple bundle version restrictions).
var stableVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`)

func validVersion(version string) bool {
	if version == "0.0.0" || !stableVersion.MatchString(version) {
		return false
	}
	for _, part := range strings.Split(version, ".") {
		if _, err := strconv.ParseUint(part, 10, 16); err != nil {
			return false
		}
	}
	return true
}

func run(args []string, out io.Writer) error {
	// The interface has no paths, permission switches, inherited flag
	// forwarding, environment overrides, or source/asset download arguments.
	if len(args) != 2 {
		return errors.New("expected target and stable candidate version only")
	}
	target, version := args[0], args[1]
	if !validVersion(version) {
		return errors.New("invalid stable numeric candidate version")
	}
	d := Draft{
		SchemaVersion:     1,
		Status:            "blocked-draft",
		ReleaseReady:      false,
		Version:           version,
		Product:           productName,
		InstalledIdentity: appIdentity,
		ReservedURLScheme: reservedScheme,
		Operations:        OperationPolicy{PreserveUserData: true},
		Stage:             StageDraft{LayoutUnverified: true},
	}
	// Exact identifiers shared with the offline distribution draft. These
	// are planned filenames, not claims of available target builds.
	switch target {
	case "macos-arm64", "macos-x86_64":
		d.Platform, d.Architecture = "macos", strings.TrimPrefix(target, "macos-")
		d.CandidateFilename = fmt.Sprintf("%s-%s-%s.dmg", productName, version, target)
		d.Stage.Executable = "Tori.app/Contents/MacOS/Tori"
		d.Stage.BackendDirectory = "Tori.app/Contents/Resources/tori-server"
		d.MacOS = &MacOSDraft{
			BundleName:      "Tori.app",
			DataRoot:        "~/Library/Application Support/Tori",
			InstallLocation: "~/Applications/Tori.app",
			HomebrewToken:   "toriskr-tori",
			InfoPlistPath:   "Tori.app/Contents/Info.plist",
			InfoPlistDraft:  macIdentityPlist(version),
		}
	case "windows-x64", "windows-arm64":
		d.Platform, d.Architecture = "windows", strings.TrimPrefix(target, "windows-")
		d.CandidateFilename = fmt.Sprintf("%s-%s-%s.exe", productName, version, target)
		d.Stage.Executable = "Tori.exe"
		d.Stage.BackendDirectory = "tori-server"
		d.Windows = &WindowsDraft{
			WinGetID:                 "TorisKR.Tori",
			InstallRoot:              `%LOCALAPPDATA%\Programs\TorisKR\Tori`,
			DataRoot:                 `%APPDATA%\Tori`,
			RequestExecutionLevel:    "user",
			RegistryHive:             "HKCU",
			ProductRegistryKey:       `Software\TorisKR\Tori`,
			UninstallRegistryKey:     `Software\Microsoft\Windows\CurrentVersion\Uninstall\TorisKR.Tori`,
			AppUserModelID:           appIdentity,
			UninstallerName:          "Uninstall Tori.exe",
			ReservedServiceName:      "TorisKRToriServer",
			NSISIdentityIncludeDraft: windowsIdentityInclude(version),
		}
	default:
		return errors.New("unsupported draft target")
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(d)
}

// No URL registration, document association, updater, entitlements,
// optional helper, or minimum system version is granted by this draft.
// Only fixed identifiers and the previously validated version enter XML.
func macIdentityPlist(version string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>%s</string>
  <key>CFBundleDisplayName</key><string>%s</string>
  <key>CFBundleIdentifier</key><string>%s</string>
  <key>CFBundleExecutable</key><string>Tori</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>%s</string>
  <key>CFBundleVersion</key><string>%s</string>
</dict>
</plist>
`, productName, productName, appIdentity, version, version)
}

// An intentionally noncompilable identity include, not an NSIS installer.
// No Section, hook, registry action, runtime invocation, or file removal
// can be generated by the source-preview tool.
func windowsIdentityInclude(version string) string {
	return fmt.Sprintf(`!error "Tori source preview: installer generation is disabled"
!define TORI_PRODUCT "%s"
!define TORI_VERSION "%s"
!define TORI_EXE "Tori.exe"
!define TORI_INSTALL_ROOT "$LOCALAPPDATA\Programs\TorisKR\Tori"
!define TORI_DATA_ROOT "$APPDATA\Tori"
!define TORI_AUMID "%s"
!define TORI_REGISTRY_HIVE "HKCU"
!define TORI_PRODUCT_KEY "Software\TorisKR\Tori"
!define TORI_UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\TorisKR.Tori"
!define TORI_UNINSTALLER "Uninstall Tori.exe"
!define TORI_EXECUTION_LEVEL "user"
`, productName, version, appIdentity)
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Tori packaging identity draft:", err)
		os.Exit(2)
	}
}
