package main

import (
	"errors"
	"fmt"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/yetone/alma/desktop-native/packaging/tori/payloadverify"
	"github.com/yetone/alma/desktop-native/packaging/tori/stageidentity"
)

type command struct {
	Tool string   `json:"tool"` // absolute OS path or unresolved reviewed pinned-tool identifier
	Args []string `json:"args"` // literal argv relative to fresh private work root; never a shell
}
type recipe struct {
	SchemaVersion        int                          `json:"schema_version"`
	Status               string                       `json:"status"`
	SourceCommit         string                       `json:"source_commit"`
	Target               string                       `json:"target"`
	Version              string                       `json:"version"`
	BuildVersion         string                       `json:"build_version"`
	Artifact             string                       `json:"artifact"`
	BackendReceiptSHA256 string                       `json:"backend_receipt_sha256"`
	NativeEvidenceSHA256 string                       `json:"native_evidence_sha256"`
	Files                []payloadverify.FileEvidence `json:"inert_payload_files"`
	Ownership            payloadverify.OwnershipPlan  `json:"ownership"`
	Commands             []command                    `json:"planned_tool_argv"`
	NSISBlueprint        string                       `json:"blocked_nsis_blueprint,omitempty"`
	FutureInstallRoot    string                       `json:"future_install_root"`
	MissingBackend       []string                     `json:"missing_backend"`
	RequiredReviews      []string                     `json:"required_reviews"`
	BuildAuthorized      bool                         `json:"build_authorized"`
	ReleaseReady         bool                         `json:"release_ready"`
	OutputCreated        bool                         `json:"output_created"`
}

var hex40 = regexp.MustCompile("^[0-9a-f]{40}$")
var hex64 = regexp.MustCompile("^[0-9a-f]{64}$")
var component = regexp.MustCompile("^[A-Za-z0-9_@.+-]+$")
var currentMissing = []string{"dependency-closure", "installation-validation", "native-dependencies", "native-desktop-app", "node-compile-inventory", "node-server", "node-workers", "redistribution-review", "release-approval", "runtime-validation", "signing-notarization"}

func digest(s string, re *regexp.Regexp) bool { return re.MatchString(s) && strings.Trim(s, "0") != "" }
func validVersion(id stageidentity.Identity, source, version string) bool {
	return stageidentity.Validate(id) == nil && digest(source, hex40) &&
		(id.Target == "macos-arm64" || id.Target == "windows-x64") &&
		(version == id.Version || version == id.Version+"-preview.g"+source)
}
func safeLeaf(p string) bool {
	if p == "" || len(p) > 240 || path.Clean(p) != p || path.IsAbs(p) || p == "." {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if !component.MatchString(part) || part == "." || part == ".." || strings.HasSuffix(part, ".") || len(part) > 120 {
			return false
		}
		stem := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if slices.Contains([]string{"CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9"}, stem) {
			return false
		}
	}
	return true
}
func exactRows(id stageidentity.Identity) map[string]string {
	ext, prefix := "", ""
	out := map[string]string{id.Executable: "desktop-executable"}
	if id.MacOS != nil {
		prefix = "Tori.app/Contents/Resources/"
		out[id.MacOS.InfoPlistPath] = "info-plist"
	} else {
		ext = ".exe"
	}
	out[id.BackendDirectory+"/bin/tori-server"+ext] = "go-backend"
	out[id.BackendDirectory+"/bin/node"+ext] = "node-runtime"
	out[id.BackendDirectory+"/licenses/node/LICENSE"] = "node-license"
	out[prefix+"LICENSE"] = "source-license"
	out[prefix+"THIRD_PARTY_NOTICES.md"] = "third-party-notices"
	out[prefix+"SBOM.json"] = "sbom"
	return out
}
func owned(id stageidentity.Identity, files []payloadverify.FileEvidence) payloadverify.OwnershipPlan {
	var o payloadverify.OwnershipPlan
	if id.MacOS != nil {
		o.InstallRoot = id.MacOS.InstallLocation
		o.PreserveDataRoot = id.MacOS.DataRoot
	} else {
		o.InstallRoot = id.Windows.InstallRoot
		o.PreserveDataRoot = id.Windows.DataRoot
	}
	for _, f := range files {
		rel := f.Path
		if id.MacOS != nil {
			rel = strings.TrimPrefix(rel, "Tori.app/")
		}
		o.OwnedFiles = append(o.OwnedFiles, payloadverify.OwnedFile{Source: f.Path, InstallRelative: rel})
		o.UninstallOwnedLeaves = append(o.UninstallOwnedLeaves, rel)
	}
	return o
}

// completeOwnership is still a disabled logical plan. Unlike the partial
// receipt's base Windows root, a complete admission is bound to one immutable
// version directory. No install or uninstall operation is enabled.
func completeOwnership(id stageidentity.Identity, version string, files []payloadverify.FileEvidence) payloadverify.OwnershipPlan {
	o := owned(id, files)
	if id.Windows != nil {
		o.InstallRoot += "\\versions\\" + version
	}
	return o
}

func validFiles(files []payloadverify.FileEvidence) bool {
	if len(files) == 0 || len(files) > 50000 {
		return false
	}
	// Exact sorted paths and case-insensitive prefix identities on both targets.
	// Deny file/directory aliases, DOS devices and alternate streams everywhere.
	type entry struct {
		original string
		leaf     bool
	}
	seen := map[string]entry{}
	last := ""
	var total int64
	for _, f := range files {
		if !safeLeaf(f.Path) || f.Path <= last || f.Size <= 0 || f.Size > 256<<20 || f.Mode != "0600" || !digest(f.SHA256, hex64) || f.Role == "" {
			return false
		}
		last = f.Path
		total += f.Size
		if total > 512<<20 {
			return false
		}
		for p := f.Path; p != "."; p = path.Dir(p) {
			key := strings.ToLower(p)
			leaf := p == f.Path
			if before, ok := seen[key]; ok && (before.original != p || before.leaf || leaf) {
				return false
			}
			seen[key] = entry{p, leaf}
		}
	}
	return true
}
func toolPlan(id stageidentity.Identity, artifact string, files []payloadverify.FileEvidence) []command {
	if id.MacOS != nil {
		return []command{
			{"/usr/bin/codesign", []string{"--verify", "--deep", "--strict", "--verbose=2", "payload/Tori.app"}},
			{"/usr/bin/hdiutil", []string{"create", "-format", "UDZO", "-volname", "Tori", "-srcfolder", "payload", "out/" + artifact}},
			{"/usr/bin/hdiutil", []string{"verify", "out/" + artifact}},
		}
	}
	var out []command
	for _, f := range files {
		switch strings.ToLower(path.Ext(f.Path)) {
		case ".exe", ".dll", ".node":
			out = append(out, command{"pinned-windows-signtool", []string{"verify", "/pa", "/all", "payload/" + f.Path}})
		}
	}
	return append(out, command{"pinned-windows-makensis", []string{"/V2", "/WX", "/NOCD", "installer.nsi"}})
}
func artifactName(id stageidentity.Identity, v string) string {
	ext := ".dmg"
	if id.Windows != nil {
		ext = ".exe"
	}
	return "Tori-" + v + "-" + id.Target + ext
}

// Fixed extraction directives describe a future explicit NSIS source list;
// the first unconditional error keeps this noncompilable. Nothing extracts
// into a user's final directory or removes anything. A separate signed,
// handle-safe installer broker and its immutable script review are missing.
func windowsBlueprint(id stageidentity.Identity, artifact, version string, files []payloadverify.FileEvidence) string {
	var b strings.Builder
	b.WriteString("!error \"Tori preview: reviewed signed install broker and complete payload unavailable\"\n")
	fmt.Fprintf(&b, "Unicode true\nName \"Tori\"\nOutFile \"out\\%s\"\nRequestExecutionLevel user\n; Future destination reviewed by native broker only: %s\\versions\\%s\n; No final destination, registry, overwrite, migration, hooks or removal.\n", artifact, id.Windows.InstallRoot, version)
	b.WriteString("; Exact private extraction inventory (not an installer section):\n")
	for _, f := range files {
		rel := strings.ReplaceAll(f.Path, "/", "\\")
		dir := strings.ReplaceAll(path.Dir(f.Path), "/", "\\")
		dest := "$PLUGINSDIR\\tori-payload"
		if dir != "." {
			dest += "\\" + dir
		}
		fmt.Fprintf(&b, "; SetOutPath \"%s\"\n; File \"payload\\%s\"\n", dest, rel)
	}
	return b.String()
}
func planVerified(q payloadverify.Request, r payloadverify.Report, version string) (recipe, error) {
	id := q.Identity
	if !validVersion(id, q.SourceCommit, version) || !digest(q.BackendReceiptSHA256, hex64) || !digest(q.NativeEvidenceSHA256, hex64) {
		return recipe{}, errors.New("invalid reviewed recipe identity")
	}
	if r.SchemaVersion != 1 || r.Status != "blocked-incomplete-payload" || !r.PayloadVerified || r.PackageReady || r.RuntimeVerified || r.ReleaseReady ||
		r.Target != id.Target || r.Version != id.Version || r.SourceCommit != q.SourceCommit || r.BackendReceiptSHA256 != q.BackendReceiptSHA256 || r.NativeEvidenceSHA256 != q.NativeEvidenceSHA256 ||
		!slices.Equal(r.MissingBackend, currentMissing) || len(r.Unverified) == 0 || !validFiles(r.Files) {
		return recipe{}, errors.New("only exact verified partial inert payload is recognized; no packaging authorization")
	}
	want := exactRows(id)
	if len(r.Files) != len(want) {
		return recipe{}, errors.New("unexpected partial payload inventory")
	}
	for _, f := range r.Files {
		if want[f.Path] != f.Role {
			return recipe{}, errors.New("unexpected partial payload role/path")
		}
	}
	if !reflect.DeepEqual(r.Ownership, owned(id, r.Files)) {
		return recipe{}, errors.New("payload ownership differs from exact disabled Tori plan")
	}
	artifact := artifactName(id, version)
	p := recipe{SchemaVersion: 1, Status: "blocked-incomplete-native-recipe", SourceCommit: q.SourceCommit, Target: id.Target, Version: id.Version, BuildVersion: version, Artifact: artifact, BackendReceiptSHA256: q.BackendReceiptSHA256, NativeEvidenceSHA256: q.NativeEvidenceSHA256, Files: slices.Clone(r.Files), Ownership: owned(id, r.Files), Commands: toolPlan(id, artifact, r.Files), MissingBackend: slices.Clone(r.MissingBackend), RequiredReviews: []string{"complete independently verified payload and compiler/lock/held-asset provenance", "signed payload admission bound to target/source tree, exact files and independent license/SBOM review", "target-native tooling, signature and notarization/Authenticode checks", "fresh native install, update, rollback and data-preserving removal validation", "independently verified final artifact SHA, platform signature/runtime/install proof and signed release manifest"}}
	p.FutureInstallRoot = completeOwnership(id, version, r.Files).InstallRoot
	if id.Windows != nil {
		p.NSISBlueprint = windowsBlueprint(id, artifact, version, r.Files)
		p.RequiredReviews = append(p.RequiredReviews, "signed handle-relative Windows install broker, fixed known-folder ownership and no-reparse no-overwrite semantics")
	}
	return p, nil
}
