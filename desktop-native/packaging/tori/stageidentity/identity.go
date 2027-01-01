// Package stageidentity defines the independent Tori native staging identity.
// It is a pure, blocked planning contract, not a mygo config, installer,
// signer, updater, release authorization, or filesystem/tool adapter.
package stageidentity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

const (
	ProductName = "Tori"
	Slug        = "tori"
	AppID       = "com.toris.tori.native"
	Scheme      = "toriskr-tori" // Reserved only; not registered.
	RuntimeName = "tori-server-runtime"
	// The retained Go import/module name is source attribution and build
	// resolution, not an installed app, data, protocol or installer identity.
	SourceMain = "github.com/yetone/alma/desktop-native"
)

var ErrNativeStageDisabled = errors.New("Tori source preview: native staging and packaging are disabled until independent runtime and installer review")

type Identity struct {
	Target           string   `json:"target"`
	Version          string   `json:"version"`
	Platform         string   `json:"platform"`
	Architecture     string   `json:"architecture"`
	Name             string   `json:"name"`
	Slug             string   `json:"slug"`
	Identifier       string   `json:"identifier"`
	SourceMain       string   `json:"source_main"`
	CandidateFile    string   `json:"candidate_file"`
	Executable       string   `json:"executable"`
	BackendDirectory string   `json:"backend_directory"`
	RuntimePackage   string   `json:"runtime_package"`
	ReservedScheme   string   `json:"reserved_scheme"`
	Policy           Policy   `json:"operation_policy"`
	MacOS            *MacOS   `json:"macos"`
	Windows          *Windows `json:"windows"`
}

// Every operation remains false and every active registration/configuration
// is empty in the accepted draft. These are deliberately typed unknown-free
// fields rather than an arbitrary map of mygo, NSIS or signing commands.
type Policy struct {
	Packaging           bool     `json:"packaging"`
	Installer           bool     `json:"installer"`
	Publication         bool     `json:"publication"`
	Signing             bool     `json:"signing"`
	Notarization        bool     `json:"notarization"`
	HelperEntitlements  bool     `json:"helper_entitlements"`
	AutoUpdate          bool     `json:"auto_update"`
	WriteUpdateConfig   bool     `json:"write_update_config"`
	URLRegistration     bool     `json:"url_registration"`
	ServiceRegistration bool     `json:"service_registration"`
	LegacyServiceHooks  bool     `json:"legacy_service_hooks"`
	InstallHooks        bool     `json:"install_hooks"`
	UninstallHooks      bool     `json:"uninstall_hooks"`
	LegacyTakeover      bool     `json:"legacy_takeover"`
	PriorInstallRemoval bool     `json:"prior_install_removal"`
	PreserveUserData    bool     `json:"preserve_user_data"`
	UpdateFeed          string   `json:"update_feed"`
	UpdateChannel       string   `json:"update_channel"`
	SigningCommand      string   `json:"signing_command"`
	SigningIdentity     string   `json:"signing_identity"`
	NotaryProfile       string   `json:"notary_profile"`
	InstallerInclude    string   `json:"installer_include"`
	LegacyInstallDir    string   `json:"legacy_install_dir"`
	LegacyUninstallKey  string   `json:"legacy_uninstall_key"`
	RegisteredSchemes   []string `json:"registered_schemes"`
	RemovalPaths        []string `json:"removal_paths"`
}

type MacOS struct {
	BundleName      string `json:"bundle_name"`
	DataRoot        string `json:"data_root"`
	InstallLocation string `json:"install_location"`
	HomebrewToken   string `json:"homebrew_token"`
	InfoPlistPath   string `json:"info_plist_path"`
}

type Windows struct {
	WinGetID              string `json:"winget_id"`
	InstallRoot           string `json:"install_root"`
	DataRoot              string `json:"data_root"`
	RequestExecutionLevel string `json:"execution_level"`
	RegistryHive          string `json:"registry_hive"`
	ProductRegistryKey    string `json:"product_registry_key"`
	UninstallRegistryKey  string `json:"uninstall_registry_key"`
	AppUserModelID        string `json:"app_user_model_id"`
	UninstallerName       string `json:"uninstaller_name"`
	ReservedServiceName   string `json:"reserved_service_name"`
}

var stableVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`)

func ValidVersion(version string) bool {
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

// New returns only proposed DMG/EXE identities. No input paths, certificates,
// tools, environment, or platform state are accessed. The identity is not
// native runtime/installer evidence; all operations remain disabled.
func New(target, version string) (Identity, error) {
	if !ValidVersion(version) {
		return Identity{}, errors.New("invalid stable numeric candidate version")
	}
	p := Identity{
		Target: target, Version: version, Name: ProductName, Slug: Slug,
		Identifier: AppID, SourceMain: SourceMain, RuntimePackage: RuntimeName,
		ReservedScheme: Scheme, Policy: Policy{PreserveUserData: true},
	}
	switch target {
	case "macos-arm64", "macos-x86_64":
		p.Platform, p.Architecture = "macos", strings.TrimPrefix(target, "macos-")
		p.CandidateFile = fmt.Sprintf("%s-%s-%s.dmg", ProductName, version, target)
		p.Executable = "Tori.app/Contents/MacOS/Tori"
		p.BackendDirectory = "Tori.app/Contents/Resources/tori-server"
		p.MacOS = &MacOS{
			BundleName: "Tori.app", DataRoot: "~/Library/Application Support/Tori",
			InstallLocation: "~/Applications/Tori.app", HomebrewToken: "toriskr-tori",
			InfoPlistPath: "Tori.app/Contents/Info.plist",
		}
	case "windows-x64", "windows-arm64":
		p.Platform, p.Architecture = "windows", strings.TrimPrefix(target, "windows-")
		p.CandidateFile = fmt.Sprintf("%s-%s-%s.exe", ProductName, version, target)
		p.Executable, p.BackendDirectory = "Tori.exe", "tori-server"
		p.Windows = &Windows{
			WinGetID: "TorisKR.Tori", InstallRoot: `%LOCALAPPDATA%\Programs\TorisKR\Tori`,
			DataRoot: `%APPDATA%\Tori`, RequestExecutionLevel: "user", RegistryHive: "HKCU",
			ProductRegistryKey:   `Software\TorisKR\Tori`,
			UninstallRegistryKey: `Software\Microsoft\Windows\CurrentVersion\Uninstall\TorisKR.Tori`,
			AppUserModelID:       AppID, UninstallerName: "Uninstall Tori.exe",
			ReservedServiceName: "TorisKRToriServer",
		}
	default:
		return Identity{}, errors.New("unsupported draft target")
	}
	return p, nil
}

// Validate accepts only the exact canonical, blocked identity for the same
// target/version. No filepath normalization, case folding, shell expansion
// or prefix matching can turn an alternate identity/path into an allowed one.
// Errors intentionally do not echo unreviewed paths or signing metadata.
func Validate(got Identity) error {
	want, err := New(got.Target, got.Version)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(got.Policy, want.Policy) {
		return errors.New("native stage operation policy is not the exact disabled Tori contract")
	}
	if !reflect.DeepEqual(got, want) {
		return errors.New("native stage identity is not the exact independent Tori contract")
	}
	return nil
}

// DecodeCanonical validates bytes produced by json.Marshal(New(...)).
// Requiring a canonical object (apart from whitespace) rejects missing and
// extra fields, duplicate keys, case aliases, unknown nested settings and
// trailing data. This is a deliberately narrow evidence format, not a
// general-purpose mygo/NSIS parser or a new packaging entry point.
func DecodeCanonical(raw []byte) (Identity, error) {
	const maxSize = 32 * 1024
	if len(raw) == 0 || len(raw) > maxSize {
		return Identity{}, errors.New("native stage identity evidence size invalid")
	}
	var got Identity
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&got); err != nil {
		return Identity{}, errors.New("native stage identity evidence contains unsupported fields or values")
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return Identity{}, errors.New("native stage identity evidence contains trailing data")
	}
	if err := Validate(got); err != nil {
		return Identity{}, err
	}
	canonical, err := json.Marshal(got)
	if err != nil {
		return Identity{}, errors.New("native stage identity evidence encoding invalid")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil || !bytes.Equal(compact.Bytes(), canonical) {
		return Identity{}, errors.New("native stage identity evidence is not canonical")
	}
	return got, nil
}

// RefuseNativeStage is the separate hard operation gate. Even a correct
// Tori identity is not authorization to stage or invoke packaging tools.
func RefuseNativeStage(got Identity) error {
	if err := Validate(got); err != nil {
		return fmt.Errorf("%w: %s", ErrNativeStageDisabled, err)
	}
	return ErrNativeStageDisabled
}
