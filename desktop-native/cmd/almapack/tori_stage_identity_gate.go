package main

import "github.com/yetone/alma/desktop-native/packaging/tori/stageidentity"

// Exact inherited identities kept in one place so the pre-stage refusal
// reviews the same values the retained upstream builder would emit.
const (
	legacyStageName           = "Alma"
	legacyStageSlug           = "alma"
	legacyStageIdentifier     = "com.toris.tori"
	legacyStageScheme         = "alma"
	legacyStageBackend        = "alma-server"
	legacyStageRuntimePackage = "alma-server-runtime"
	legacyStageMain           = "github.com/yetone/alma/desktop-native"
)

// refuseInheritedNativeStage consumes only in-memory options and fixed
// identity literals. No environment lookup (in particular no cert/password),
// path resolution, filesystem call, signing command or package tool here.
// The actual legacy updater/install hooks are inherently incompatible; even
// a future exact Tori draft cannot enable stage/build through this method.
func (p *packer) refuseInheritedNativeStage() error {
	target := map[string]string{
		"darwin/arm64": "macos-arm64", "darwin/amd64": "macos-x86_64",
		"windows/arm64": "windows-arm64", "windows/amd64": "windows-x64",
	}[p.goos+"/"+p.goarch]
	candidate, err := stageidentity.New(target, p.version)
	if err != nil {
		return stageidentity.ErrNativeStageDisabled
	}
	candidate.Name, candidate.Slug, candidate.Identifier = legacyStageName, legacyStageSlug, legacyStageIdentifier
	candidate.RuntimePackage, candidate.SourceMain = legacyStageRuntimePackage, legacyStageMain
	candidate.ReservedScheme = legacyStageScheme
	candidate.BackendDirectory = legacyStageBackend
	if p.goos == "darwin" {
		candidate.Executable = legacyStageName + ".app/Contents/MacOS/" + legacyStageName
		candidate.BackendDirectory = legacyStageName + ".app/Contents/Resources/" + legacyStageBackend
	} else {
		candidate.Executable = legacyStageName + ".exe"
	}
	// The old code unconditionally writes app-update.yml and registers
	// alma://. Its Windows hooks may touch old service/registry/files even
	// with -electron-takeover=false; the Mac stage adds helper entitlements.
	isWin, isMac := p.goos == "windows", p.goos == "darwin"
	candidate.Policy = stageidentity.Policy{
		Packaging: true, Installer: p.installer, AutoUpdate: true,
		WriteUpdateConfig: true, UpdateFeed: p.feedURL, UpdateChannel: p.channel,
		URLRegistration: true, RegisteredSchemes: []string{legacyStageScheme},
		Signing:            p.identity != "" || p.x4.requireSigning || p.x4.signDryRun || p.x4.winSignFile != "" || p.x4.winSignCommand != "",
		HelperEntitlements: isMac, InstallHooks: isWin, UninstallHooks: isWin,
		LegacyServiceHooks: isWin, LegacyTakeover: p.z1.takeover,
		PriorInstallRemoval: p.z1.takeover, PreserveUserData: false,
		LegacyInstallDir: p.k2.winInstallDir,
		Publication:      p.k2.publishDir != "" || p.k2.publishURL != "" || p.k2.uploadCmd != "",
	}
	if isWin {
		candidate.Policy.LegacyUninstallKey = z1ElectronGUID
		candidate.Policy.InstallerInclude = "almapack-installer.nsh"
	}
	return stageidentity.RefuseNativeStage(candidate)
}
