package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

func draftFor(t *testing.T, target, version string) Draft {
	t.Helper()
	var out bytes.Buffer
	if err := run([]string{target, version}, &out); err != nil {
		t.Fatal(err)
	}
	var d Draft
	dec := json.NewDecoder(&out)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		t.Fatal(err)
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		t.Fatalf("unexpected trailing stdout: %v", err)
	}
	return d
}

func TestToriPackagingDraftTargets(t *testing.T) {
	for _, tt := range []struct {
		target, platform, arch, filename, program, backend string
	}{
		{"macos-arm64", "macos", "arm64", "Tori-0.1.0-macos-arm64.dmg", "Tori.app/Contents/MacOS/Tori", "Tori.app/Contents/Resources/tori-server"},
		{"macos-x86_64", "macos", "x86_64", "Tori-0.1.0-macos-x86_64.dmg", "Tori.app/Contents/MacOS/Tori", "Tori.app/Contents/Resources/tori-server"},
		{"windows-x64", "windows", "x64", "Tori-0.1.0-windows-x64.exe", "Tori.exe", "tori-server"},
		{"windows-arm64", "windows", "arm64", "Tori-0.1.0-windows-arm64.exe", "Tori.exe", "tori-server"},
	} {
		t.Run(tt.target, func(t *testing.T) {
			d := draftFor(t, tt.target, "0.1.0")
			if d.SchemaVersion != 1 || d.Status != "blocked-draft" || d.ReleaseReady || d.Version != "0.1.0" ||
				d.Product != "Tori" || d.InstalledIdentity != "com.toris.tori.native" ||
				d.Platform != tt.platform || d.Architecture != tt.arch || d.CandidateFilename != tt.filename ||
				d.Stage.Executable != tt.program || d.Stage.BackendDirectory != tt.backend {
				t.Fatalf("malformed identity plan: %+v", d)
			}
			if !d.Stage.LayoutUnverified || d.Stage.ActualStageCreated || d.Operations.Packaging ||
				d.Operations.Signing || d.Operations.Publication || d.Operations.LegacyMigration ||
				d.Operations.AutoUpdate || d.Operations.URLRegistration || d.Operations.ServiceRegistration ||
				d.Operations.InstallHooks || d.Operations.UninstallHooks || !d.Operations.PreserveUserData ||
				d.ReservedURLScheme != "toriskr-tori" || d.Operations.UpdateFeed != "" {
				t.Fatalf("unsafe capability or misleading verification: %+v", d)
			}
			if (tt.platform == "macos") != (d.MacOS != nil) || (tt.platform == "windows") != (d.Windows != nil) {
				t.Fatalf("wrong platform policy: %+v", d)
			}
		})
	}
}

func TestToriPackagingDraftMacOSPlist(t *testing.T) {
	m := draftFor(t, "macos-arm64", "12.3.9").MacOS
	if m.BundleName != "Tori.app" || m.DataRoot != "~/Library/Application Support/Tori" ||
		m.HomebrewToken != "toriskr-tori" || m.InstallLocation != "~/Applications/Tori.app" ||
		m.InfoPlistPath != "Tori.app/Contents/Info.plist" {
		t.Fatalf("unexpected macOS metadata: %+v", m)
	}
	// Read the generated XML dictionary, checking keys and values. No
	// protocol registration, legacy identifiers, helper entitlements or
	// undocumented claims about minimum OS are emitted.
	var parsed struct {
		XMLName xml.Name `xml:"plist"`
		Dict    struct {
			Keys   []string `xml:"key"`
			Values []string `xml:"string"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal([]byte(m.InfoPlistDraft), &parsed); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"CFBundleName":               "Tori",
		"CFBundleDisplayName":        "Tori",
		"CFBundleIdentifier":         "com.toris.tori.native",
		"CFBundleExecutable":         "Tori",
		"CFBundlePackageType":        "APPL",
		"CFBundleShortVersionString": "12.3.9",
		"CFBundleVersion":            "12.3.9",
	}
	if len(parsed.Dict.Keys) != len(want) || len(parsed.Dict.Values) != len(want) {
		t.Fatalf("unexpected plist metadata: %s", m.InfoPlistDraft)
	}
	for i, k := range parsed.Dict.Keys {
		w, ok := want[k]
		if !ok || w != parsed.Dict.Values[i] {
			t.Fatalf("unexpected plist key/value: %q %q", k, parsed.Dict.Values[i])
		}
		delete(want, k)
	}
	if len(want) != 0 {
		t.Fatalf("missing plist keys: %v", want)
	}
}

func TestToriPackagingDraftWindowsIdentity(t *testing.T) {
	w := draftFor(t, "windows-x64", "1.2.3").Windows
	if w.WinGetID != "TorisKR.Tori" || w.InstallRoot != `%LOCALAPPDATA%\Programs\TorisKR\Tori` ||
		w.DataRoot != `%APPDATA%\Tori` || w.RequestExecutionLevel != "user" || w.RegistryHive != "HKCU" ||
		w.ProductRegistryKey != `Software\TorisKR\Tori` ||
		w.UninstallRegistryKey != `Software\Microsoft\Windows\CurrentVersion\Uninstall\TorisKR.Tori` ||
		w.AppUserModelID != "com.toris.tori.native" || w.UninstallerName != "Uninstall Tori.exe" ||
		w.ReservedServiceName != "TorisKRToriServer" {
		t.Fatalf("unexpected Windows identity %+v", w)
	}
	// Count separators on the decoded fields (not their JSON spelling).
	// Windows roots, registry keys and NSIS defines must use actual single
	// path separators, not doubled separators from accidental JSON escaping.
	for _, path := range []string{w.InstallRoot, w.DataRoot, w.ProductRegistryKey, w.UninstallRegistryKey, w.NSISIdentityIncludeDraft} {
		if strings.Contains(path, string([]byte{92, 92})) {
			t.Fatalf("doubled Windows separator in decoded identity: %q", path)
		}
	}
	// The text is an identity include, not a runnable installer. Its first
	// directive is an unconditional compile-time refusal.
	want := []string{
		`!error "Tori source preview: installer generation is disabled"`,
		`!define TORI_PRODUCT "Tori"`,
		`!define TORI_VERSION "1.2.3"`,
		`!define TORI_EXE "Tori.exe"`,
		`!define TORI_INSTALL_ROOT "$LOCALAPPDATA\Programs\TorisKR\Tori"`,
		`!define TORI_DATA_ROOT "$APPDATA\Tori"`,
		`!define TORI_AUMID "com.toris.tori.native"`,
		`!define TORI_REGISTRY_HIVE "HKCU"`,
		`!define TORI_PRODUCT_KEY "Software\TorisKR\Tori"`,
		`!define TORI_UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\TorisKR.Tori"`,
		`!define TORI_UNINSTALLER "Uninstall Tori.exe"`,
		`!define TORI_EXECUTION_LEVEL "user"`,
	}
	if got := strings.TrimSuffix(w.NSISIdentityIncludeDraft, "\n"); got != strings.Join(want, "\n") {
		t.Fatalf("unexpected installer identity draft:\n%s", got)
	}
}

func TestToriPackagingDraftRejectsBadCLI(t *testing.T) {
	cases := [][]string{
		nil, {"macos-arm64"}, {"macos-arm64", "1.2.3", "--publish"},
		{"--publish", "1.2.3"}, {"--sign", "1.2.3"}, {"--stage", "1.2.3"},
		{"macos-universal", "1.2.3"}, {"linux-x64", "1.2.3"}, {"windows-amd64", "1.2.3"},
		{"MACOS-ARM64", "1.2.3"}, {"macos-arm64/..", "1.2.3"}, {"windows-x64", ""},
	}
	for _, v := range []string{"0.0.0", "v1.2.3", "1", "1.2", "1.2.3.4", "01.2.3", "1.02.3", "1.2.03", "1.2.3-preview", "1.2.3+x", "1.2.3\n", "1.2.3\x00", "1.2.3\"\n!include evil", "1.2.3/../../", " 1.2.3", "-1.2.3", "65536.2.3", "1.65536.3", "1.2.65536", "123456.2.3", "１.２.３", "1.2.٣"} {
		cases = append(cases, []string{"windows-x64", v})
	}
	for i, args := range cases {
		t.Run(fmt.Sprintf("case%d", i), func(t *testing.T) {
			var out bytes.Buffer
			if err := run(args, &out); err == nil || out.Len() != 0 {
				t.Fatalf("bad arguments accepted or emitted partial draft: %q %v %q", args, err, out.String())
			}
		})
	}
	for _, v := range []string{"0.1.0", "65535.65535.65535"} {
		if got := draftFor(t, "windows-x64", v).Version; got != v {
			t.Fatal(got)
		}
	}
}

func TestToriPackagingDraftDoesNotInheritIdentity(t *testing.T) {
	for _, target := range []string{"macos-arm64", "macos-x86_64", "windows-x64", "windows-arm64"} {
		var one, two bytes.Buffer
		if err := run([]string{target, "0.1.0"}, &one); err != nil {
			t.Fatal(err)
		}
		t.Setenv("ALMA_ELECTRON_TAKEOVER", "1")
		t.Setenv("ALMA_DATA_DIR", "/not-reviewed")
		t.Setenv("ALMA_WIN_SIGN_COMMAND", "never-run")
		t.Setenv("TORI_DATA_DIR", "/not-reviewed-either")
		if err := run([]string{target, "0.1.0"}, &two); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(one.Bytes(), two.Bytes()) {
			t.Fatal("environment changed fixed draft")
		}
		lower := strings.ToLower(one.String())
		for _, needle := range []string{"alma", "https://", "hklm", "!include", "\nsection", "deleteRegKey", "execwait", "latest.yml"} {
			if strings.Contains(lower, strings.ToLower(needle)) {
				t.Fatalf("legacy or executable content in draft: %q", needle)
			}
		}
	}
}

func TestToriPackagingDraftMatchesReviewedSourceMetadata(t *testing.T) {
	raw, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var source struct{ Name, Identifier, Version string }
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	d := draftFor(t, "macos-arm64", source.Version)
	if d.Product != source.Name || d.InstalledIdentity != source.Identifier {
		t.Fatalf("identity drift from mygo.json: draft=%s / %s source=%+v", d.Product, d.InstalledIdentity, source)
	}
}
