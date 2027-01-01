// Package main is the offline, blocked draft generator for the standalone
// Tori app; it does not invoke the inherited packager or produce installers.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"github.com/yetone/alma/desktop-native/packaging/tori/stageidentity"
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

func run(args []string, out io.Writer) error {
	// The interface has no paths, permission switches, inherited flag
	// forwarding, environment overrides, or source/asset download arguments.
	if len(args) != 2 {
		return errors.New("expected target and stable candidate version only")
	}
	plan, err := stageidentity.New(args[0], args[1])
	if err != nil {
		return err
	}
	if err := stageidentity.Validate(plan); err != nil {
		return err
	}
	// Consume the same typed candidate used by the actual packager refusal.
	// This output remains byte-for-byte the blocked distribution draft.
	d := Draft{
		SchemaVersion: 1, Status: "blocked-draft",
		Version: plan.Version, Product: plan.Name, InstalledIdentity: plan.Identifier,
		Platform: plan.Platform, Architecture: plan.Architecture,
		CandidateFilename: plan.CandidateFile, ReservedURLScheme: plan.ReservedScheme,
		Operations: OperationPolicy{PreserveUserData: plan.Policy.PreserveUserData},
		Stage:      StageDraft{Executable: plan.Executable, BackendDirectory: plan.BackendDirectory, LayoutUnverified: true},
	}
	if m := plan.MacOS; m != nil {
		d.MacOS = &MacOSDraft{
			BundleName: m.BundleName, DataRoot: m.DataRoot, InstallLocation: m.InstallLocation,
			HomebrewToken: m.HomebrewToken, InfoPlistPath: m.InfoPlistPath,
			InfoPlistDraft: macIdentityPlist(plan),
		}
	}
	if w := plan.Windows; w != nil {
		d.Windows = &WindowsDraft{
			WinGetID: w.WinGetID, InstallRoot: w.InstallRoot, DataRoot: w.DataRoot,
			RequestExecutionLevel: w.RequestExecutionLevel, RegistryHive: w.RegistryHive,
			ProductRegistryKey: w.ProductRegistryKey, UninstallRegistryKey: w.UninstallRegistryKey,
			AppUserModelID: w.AppUserModelID, UninstallerName: w.UninstallerName,
			ReservedServiceName:      w.ReservedServiceName,
			NSISIdentityIncludeDraft: windowsIdentityInclude(plan),
		}
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(d)
}

// No URL registration, document association, updater, entitlements,
// optional helper, or minimum system version is granted by this draft.
// Only fixed identifiers and the previously validated version enter XML.
func macIdentityPlist(plan stageidentity.Identity) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>%s</string>
  <key>CFBundleDisplayName</key><string>%s</string>
  <key>CFBundleIdentifier</key><string>%s</string>
  <key>CFBundleExecutable</key><string>%s</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>%s</string>
  <key>CFBundleVersion</key><string>%s</string>
</dict>
</plist>
`, plan.Name, plan.Name, plan.Identifier, path.Base(plan.Executable), plan.Version, plan.Version)
}

// An intentionally noncompilable identity include, not an NSIS installer.
// No Section, hook, registry action, runtime invocation, or file removal
// can be generated by the source-preview tool.
func windowsIdentityInclude(plan stageidentity.Identity) string {
	w := plan.Windows
	return fmt.Sprintf(`!error "Tori source preview: installer generation is disabled"
!define TORI_PRODUCT "%s"
!define TORI_VERSION "%s"
!define TORI_EXE "%s"
!define TORI_INSTALL_ROOT "%s"
!define TORI_DATA_ROOT "%s"
!define TORI_AUMID "%s"
!define TORI_REGISTRY_HIVE "%s"
!define TORI_PRODUCT_KEY "%s"
!define TORI_UNINSTALL_KEY "%s"
!define TORI_UNINSTALLER "%s"
!define TORI_EXECUTION_LEVEL "%s"
`, plan.Name, plan.Version, plan.Executable,
		strings.Replace(w.InstallRoot, "%LOCALAPPDATA%", "$LOCALAPPDATA", 1),
		strings.Replace(w.DataRoot, "%APPDATA%", "$APPDATA", 1), w.AppUserModelID,
		w.RegistryHive, w.ProductRegistryKey, w.UninstallRegistryKey, w.UninstallerName,
		w.RequestExecutionLevel)
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Tori packaging identity draft:", err)
		os.Exit(2)
	}
}
