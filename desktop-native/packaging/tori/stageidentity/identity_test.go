package stageidentity

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func candidate(t *testing.T, target string) Identity {
	t.Helper()
	got, err := New(target, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func assertRefused(t *testing.T, p Identity) {
	t.Helper()
	if err := Validate(p); err == nil {
		t.Fatal("incompatible identity/policy validated")
	}
	if err := RefuseNativeStage(p); !errors.Is(err, ErrNativeStageDisabled) {
		t.Fatalf("hard native refusal absent: %v", err)
	}
}

func TestToriStageIdentityCanonicalAndStillBlocked(t *testing.T) {
	for _, row := range []struct{ target, exe, backend, artifact string }{
		{"macos-arm64", "Tori.app/Contents/MacOS/Tori", "Tori.app/Contents/Resources/tori-server", "Tori-0.1.0-macos-arm64.dmg"},
		{"macos-x86_64", "Tori.app/Contents/MacOS/Tori", "Tori.app/Contents/Resources/tori-server", "Tori-0.1.0-macos-x86_64.dmg"},
		{"windows-x64", "Tori.exe", "tori-server", "Tori-0.1.0-windows-x64.exe"},
		{"windows-arm64", "Tori.exe", "tori-server", "Tori-0.1.0-windows-arm64.exe"},
	} {
		t.Run(row.target, func(t *testing.T) {
			p := candidate(t, row.target)
			if p.Name != "Tori" || p.Slug != "tori" || p.Identifier != "com.toris.tori.native" ||
				p.ReservedScheme != "toriskr-tori" || p.Executable != row.exe || p.BackendDirectory != row.backend ||
				p.RuntimePackage != "tori-server-runtime" || p.CandidateFile != row.artifact ||
				p.SourceMain != "github.com/yetone/alma/desktop-native" ||
				!reflect.DeepEqual(p.Policy, Policy{PreserveUserData: true}) {
				t.Fatalf("unexpected independent draft: %+v", p)
			}
			if err := Validate(p); err != nil {
				t.Fatal(err)
			}
			if err := RefuseNativeStage(p); !errors.Is(err, ErrNativeStageDisabled) {
				t.Fatalf("valid identity enabled staging: %v", err)
			}
			b, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			got, err := DecodeCanonical(b)
			if err != nil || !reflect.DeepEqual(got, p) {
				t.Fatalf("canonical evidence did not roundtrip: %v", err)
			}
		})
	}
}

func TestToriStageIdentityRejectsLegacyAndPathAliases(t *testing.T) {
	for _, row := range []struct {
		target, name string
		change       func(*Identity)
	}{
		{"macos-arm64", "legacy name", func(p *Identity) { p.Name = "Alma" }},
		{"macos-arm64", "legacy slug", func(p *Identity) { p.Slug = "alma" }},
		{"macos-arm64", "legacy identifier", func(p *Identity) { p.Identifier = "com.yetone.alma" }},
		{"macos-arm64", "former Tori identifier", func(p *Identity) { p.Identifier = "com.toris.tori" }},
		{"macos-arm64", "legacy URL scheme", func(p *Identity) { p.ReservedScheme = "alma" }},
		{"macos-arm64", "registered Tori scheme not yet permitted", func(p *Identity) { p.Policy.RegisteredSchemes = []string{"toriskr-tori"} }},
		{"macos-arm64", "legacy app path", func(p *Identity) { p.Executable = "Alma.app/Contents/MacOS/Alma" }},
		{"macos-arm64", "legacy backend", func(p *Identity) { p.BackendDirectory = "Tori.app/Contents/Resources/alma-server" }},
		{"macos-arm64", "legacy runtime", func(p *Identity) { p.RuntimePackage = "alma-server-runtime" }},
		{"macos-arm64", "legacy feed", func(p *Identity) { p.Policy.UpdateFeed = "https://updates.alma.now/" }},
		{"macos-arm64", "new feed still unreviewed", func(p *Identity) { p.Policy.UpdateFeed = "https://updates.tori.invalid/" }},
		{"macos-arm64", "legacy channel", func(p *Identity) { p.Policy.UpdateChannel = "latest" }},
		{"macos-arm64", "legacy bundle", func(p *Identity) { p.MacOS.BundleName = "Alma.app" }},
		{"macos-arm64", "legacy data", func(p *Identity) { p.MacOS.DataRoot = "~/Library/Application Support/alma" }},
		{"macos-arm64", "legacy install", func(p *Identity) { p.MacOS.InstallLocation = "/Applications/Alma.app" }},
		{"macos-arm64", "adjacent traversal", func(p *Identity) { p.Executable = "Tori.app/../Alma.app/Contents/MacOS/Alma" }},
		{"macos-arm64", "unverified output file", func(p *Identity) { p.CandidateFile = "../Alma.dmg" }},
		{"macos-arm64", "source-main injection", func(p *Identity) { p.SourceMain = "other.example/exec" }},
		{"macos-arm64", "wrong platform", func(p *Identity) { p.Platform = "windows" }},
		{"macos-arm64", "wrong arch", func(p *Identity) { p.Architecture = "x86_64" }},
		{"macos-arm64", "missing target metadata", func(p *Identity) { p.MacOS = nil }},
		{"macos-arm64", "extra target metadata", func(p *Identity) { p.Windows = &Windows{} }},
		{"windows-x64", "legacy executable", func(p *Identity) { p.Executable = "Alma.exe" }},
		{"windows-x64", "legacy install", func(p *Identity) { p.Windows.InstallRoot = `%LOCALAPPDATA%\Programs\Alma` }},
		{"windows-x64", "legacy data", func(p *Identity) { p.Windows.DataRoot = `%APPDATA%\alma` }},
		{"windows-x64", "legacy AUMID", func(p *Identity) { p.Windows.AppUserModelID = "com.yetone.alma" }},
		{"windows-x64", "legacy uninstall GUID", func(p *Identity) {
			p.Windows.UninstallRegistryKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\53efb302-dbc3-52a1-8bb5-041beae96976`
		}},
		{"windows-x64", "legacy registry hive", func(p *Identity) { p.Windows.RegistryHive = "HKLM" }},
		{"windows-x64", "legacy service", func(p *Identity) { p.Windows.ReservedServiceName = "AlmaScreen" }},
		{"windows-x64", "legacy uninstaller", func(p *Identity) { p.Windows.UninstallerName = "Uninstall Alma.exe" }},
		{"windows-x64", "elevation", func(p *Identity) { p.Windows.RequestExecutionLevel = "admin" }},
		{"windows-x64", "case alias", func(p *Identity) { p.Windows.InstallRoot = `%localappdata%\Programs\TorisKR\Tori` }},
		{"windows-x64", "path traversal", func(p *Identity) { p.Windows.InstallRoot = `%LOCALAPPDATA%\Programs\TorisKR\..\Alma` }},
		{"windows-x64", "device path", func(p *Identity) { p.Windows.InstallRoot = `\\?\C:\Program Files\Alma` }},
		{"windows-x64", "UNC path", func(p *Identity) { p.Windows.InstallRoot = `\\server\share\Alma` }},
		{"windows-x64", "trailing dot", func(p *Identity) { p.Windows.InstallRoot += "." }},
		{"windows-x64", "drive-relative", func(p *Identity) { p.Windows.InstallRoot = `C:Alma` }},
		{"windows-x64", "mixed target", func(p *Identity) { p.Target = "macos-arm64" }},
	} {
		t.Run(row.name, func(t *testing.T) {
			p := candidate(t, row.target)
			row.change(&p)
			assertRefused(t, p)
		})
	}
}

// Test every operation field rather than maintaining a permissive hand-picked
// blacklist that forgets new installer/removal fields.
func TestToriStageIdentityAllPolicyMutationsRefused(t *testing.T) {
	fields := reflect.TypeOf(Policy{})
	for i := 0; i < fields.NumField(); i++ {
		t.Run(fields.Field(i).Name, func(t *testing.T) {
			p := candidate(t, "windows-x64")
			field := reflect.ValueOf(&p.Policy).Elem().Field(i)
			switch field.Kind() {
			case reflect.Bool:
				field.SetBool(!field.Bool())
			case reflect.String:
				field.SetString("unreviewed-setting-do-not-echo")
			case reflect.Slice:
				field.Set(reflect.ValueOf([]string{"unreviewed-path"}))
			default:
				t.Fatal("new policy field requires a refusal test")
			}
			assertRefused(t, p)
			if err := Validate(p); strings.Contains(err.Error(), "unreviewed-setting-do-not-echo") {
				t.Fatal("unreviewed signing/identity metadata echoed in error")
			}
		})
	}
}

func TestToriStageIdentityStrictCanonicalEvidence(t *testing.T) {
	p := candidate(t, "windows-x64")
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name string
		raw  []byte
	}{
		{"unknown top-level", bytes.Replace(b, []byte(`"version":"0.1.0"`), []byte(`"version":"0.1.0","unknown":false`), 1)},
		{"unknown signing", bytes.Replace(b, []byte(`"signing":false`), []byte(`"signing":false,"signCommand":"unreviewed"`), 1)},
		{"unknown updater", bytes.Replace(b, []byte(`"auto_update":false`), []byte(`"auto_update":false,"update":{"feed":"unknown"}`), 1)},
		{"unknown installer removal", bytes.Replace(b, []byte(`"installer":false`), []byte(`"installer":false,"uninstall":{"remove":["Alma"]}`), 1)},
		{"duplicate exact", bytes.Replace(b, []byte(`"signing":false`), []byte(`"signing":false,"signing":false`), 1)},
		{"duplicate overridden", bytes.Replace(b, []byte(`"signing":false`), []byte(`"signing":true,"signing":false`), 1)},
		{"case alias", bytes.Replace(b, []byte(`"signing":false`), []byte(`"Signing":false`), 1)},
		{"omitted false", bytes.Replace(b, []byte(`"signing":false,`), nil, 1)},
		{"null accepted false field", bytes.Replace(b, []byte(`"signing":false`), []byte(`"signing":null`), 1)},
		{"unknown Windows hook", bytes.Replace(b, []byte(`"registry_hive":"HKCU"`), []byte(`"registry_hive":"HKCU","installerInclude":"legacy.nsh"`), 1)},
		{"trailing evidence", append(append([]byte(nil), b...), []byte(` {}`)...)},
		{"too large", bytes.Repeat([]byte(" "), 32*1024+1)},
	} {
		t.Run(row.name, func(t *testing.T) {
			if bytes.Equal(row.raw, b) {
				t.Fatal("test mutation did not apply")
			}
			if _, err := DecodeCanonical(row.raw); err == nil {
				t.Fatal("noncanonical/unreviewed evidence accepted")
			}
		})
	}
	pretty, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonical(pretty); err != nil {
		t.Fatal("canonical object whitespace rejected", err)
	}
}
