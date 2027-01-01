// Package payloadverify checks an inert native-payload ownership plan against
// independently pinned backend-v2 and native-file evidence. It is not an
// assembler, installer, updater, uninstaller or release authorization.
package payloadverify

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/yetone/alma/desktop-native/packaging/tori/stageidentity"
)

const (
	maxReceipt = 64 * 1024
	maxFile    = 256 * 1024 * 1024
	maxText    = 16 * 1024 * 1024
	maxTotal   = 512 * 1024 * 1024
)

var (
	hex40 = regexp.MustCompile(`^[0-9a-f]{40}$`)
	hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// Exact current stage-v2 macOS/Windows partial status. A future
	// independently verified full closure needs its own reviewed schema.
	partialMissing = []string{"dependency-closure", "installation-validation", "native-dependencies",
		"native-desktop-app", "node-compile-inventory", "node-server", "node-workers",
		"redistribution-review", "release-approval", "runtime-validation", "signing-notarization"}
)

type FileEvidence struct {
	Role   string `json:"role"`
	Path   string `json:"path"` // exact relative payload path, never an OS destination
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Mode   string `json:"mode"` // inert private payload: 0600, not executable installation mode
}

type OwnedFile struct {
	Source          string `json:"source"`
	InstallRelative string `json:"install_relative"`
}

// OwnershipPlan is an inert logical destination list, not file/registry
// operations. Every possible uninstall leaf is exactly a proposed owned
// file, never a whole directory, prior install, user data or arbitrary path.
type OwnershipPlan struct {
	InstallRoot          string      `json:"install_root"`
	PreserveDataRoot     string      `json:"preserve_data_root"`
	OwnedFiles           []OwnedFile `json:"owned_files"`
	UninstallOwnedLeaves []string    `json:"uninstall_owned_leaves"`
	InstallEnabled       bool        `json:"install_enabled"`
	UpdateEnabled        bool        `json:"update_enabled"`
	UninstallEnabled     bool        `json:"uninstall_enabled"`
	RemoveDirectories    bool        `json:"remove_directories"`
	RemovePriorInstall   bool        `json:"remove_prior_install"`
	RemoveUserData       bool        `json:"remove_user_data"`
}

type NativeEvidence struct {
	SchemaVersion        int            `json:"schema_version"`
	Status               string         `json:"status"`
	Target               string         `json:"target"`
	Version              string         `json:"version"`
	SourceCommit         string         `json:"source_commit"`
	BackendReceiptSHA256 string         `json:"backend_receipt_sha256"`
	ReleaseReady         bool           `json:"release_ready"`
	Files                []FileEvidence `json:"files"` // native/notice/SBOM files only
	Ownership            OwnershipPlan  `json:"ownership"`
}

type Request struct {
	Identity             stageidentity.Identity
	SourceCommit         string
	PayloadRoot          string
	BackendReceiptPath   string
	BackendReceiptSHA256 string // independently trusted, exact stage-v2 verifier output
	NativeEvidencePath   string
	NativeEvidenceSHA256 string // independently trusted, not self-generated on verification
}

type Report struct {
	SchemaVersion        int            `json:"schema_version"`
	Status               string         `json:"status"`
	PayloadVerified      bool           `json:"payload_verified"`
	RuntimeVerified      bool           `json:"runtime_verified"`
	PackageReady         bool           `json:"package_ready"`
	ReleaseReady         bool           `json:"release_ready"`
	Target               string         `json:"target"`
	Version              string         `json:"version"`
	SourceCommit         string         `json:"source_commit"`
	BackendReceiptSHA256 string         `json:"backend_receipt_sha256"`
	NativeEvidenceSHA256 string         `json:"native_evidence_sha256"`
	Files                []FileEvidence `json:"files"`
	Ownership            OwnershipPlan  `json:"ownership"`
	MissingBackend       []string       `json:"missing_backend"`
	Unverified           []string       `json:"unverified"`
}

type backendReceipt struct {
	SchemaVersion           int               `json:"schema_version"`
	Status                  string            `json:"status"`
	ReleaseReady            *bool             `json:"release_ready"`
	RuntimeVerified         *bool             `json:"runtime_verified"`
	EmbeddedVersionVerified *bool             `json:"embedded_version_verified"`
	Target                  string            `json:"target"`
	Version                 string            `json:"version"`
	SourceCommit            string            `json:"source_commit"`
	Files                   []FileEvidence    `json:"files"`
	Missing                 []string          `json:"missing"`
	Receipts                map[string]string `json:"receipts"`
	NodeInput               struct {
		Version       string `json:"node_version"`
		ABI           int    `json:"declared_node_module_abi"`
		SourceCommit  string `json:"node_source_commit"`
		ArchiveSHA256 string `json:"node_archive_sha256"`
	} `json:"node_input"`
	DependencyClosure json.RawMessage `json:"dependency_closure"`
}

func digestOK(s string, re *regexp.Regexp) bool {
	return re.MatchString(s) && strings.Trim(s, "0") != ""
}

func sum(raw []byte) string {
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

func falseValue(v *bool) bool { return v != nil && !*v }

// Exact stage-v2 currently verifies only these two native installer targets.
// Do not manufacture a macOS x64/Windows ARM64 or full backend receipt.
func supported(id stageidentity.Identity) bool {
	return id.Target == "macos-arm64" || id.Target == "windows-x64"
}

func validateRequest(req Request) error {
	if err := stageidentity.Validate(req.Identity); err != nil {
		return err
	}
	if !supported(req.Identity) || !digestOK(req.SourceCommit, hex40) || !digestOK(req.BackendReceiptSHA256, hex64) || !digestOK(req.NativeEvidenceSHA256, hex64) {
		return errors.New("unsupported native target or invalid independent evidence identity")
	}
	return nil
}

func exactKeys(raw json.RawMessage, keys ...string) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || len(m) != len(keys) {
		return false
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}

// Stage-v2 serializes sorted Python JSON. Validate exact required keys and
// reject duplicates at every level rather than imposing Go object order.
func noDuplicates(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 8 {
			return errors.New("receipt nesting limit")
		}
		t, err := d.Token()
		if err != nil {
			return err
		}
		switch t {
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return err
				}
				key, ok := k.(string)
				if !ok || seen[strings.ToLower(key)] {
					return errors.New("duplicate or alias receipt key")
				}
				seen[strings.ToLower(key)] = true
				if err := walk(depth + 1); err != nil {
					return err
				}
			}
		case json.Delim('['):
			for d.More() {
				if err := walk(depth + 1); err != nil {
					return err
				}
			}
		default:
			return nil
		}
		_, err = d.Token()
		return err
	}
	if err := walk(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("trailing receipt data")
	}
	return nil
}

func validRow(r FileEvidence) bool {
	return r.Size > 0 && r.Size <= maxFile && r.Mode == "0600" && digestOK(r.SHA256, hex64)
}

func backendRows(req Request, raw []byte) ([]FileEvidence, []string, error) {
	if len(raw) == 0 || len(raw) > maxReceipt || sum(raw) != req.BackendReceiptSHA256 || noDuplicates(raw) != nil ||
		!exactKeys(raw, "schema_version", "status", "release_ready", "runtime_verified", "embedded_version_verified", "target", "version",
			"source_commit", "files", "missing", "receipts", "node_input", "dependency_closure") {
		return nil, nil, errors.New("stage-v2 receipt hash/schema mismatch")
	}
	var top map[string]json.RawMessage
	_ = json.Unmarshal(raw, &top)
	var fileObjects []json.RawMessage
	if json.Unmarshal(top["files"], &fileObjects) != nil || len(fileObjects) != 3 ||
		!exactKeys(top["receipts"], "go", "node_input") ||
		!exactKeys(top["node_input"], "node_version", "declared_node_module_abi", "node_source_commit", "node_archive_sha256") {
		return nil, nil, errors.New("unsupported partial stage-v2 inventory")
	}
	for _, file := range fileObjects {
		if !exactKeys(file, "role", "path", "sha256", "size", "mode") {
			return nil, nil, errors.New("invalid stage-v2 file row")
		}
	}
	var b backendReceipt
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&b) != nil || b.SchemaVersion != 2 || b.Status != "incomplete" ||
		!falseValue(b.ReleaseReady) || !falseValue(b.RuntimeVerified) || !falseValue(b.EmbeddedVersionVerified) ||
		b.Target != req.Identity.Target || b.Version != req.Identity.Version || b.SourceCommit != req.SourceCommit ||
		!slices.Equal(b.Missing, partialMissing) || string(b.DependencyClosure) != "null" ||
		!digestOK(b.Receipts["go"], hex64) || !digestOK(b.Receipts["node_input"], hex64) ||
		b.NodeInput.Version != "24.24.0" || b.NodeInput.ABI != 137 ||
		!digestOK(b.NodeInput.SourceCommit, hex40) || !digestOK(b.NodeInput.ArchiveSHA256, hex64) {
		return nil, nil, errors.New("stage-v2 partial receipt does not bind native target/version/source or missing gates")
	}
	ext := ""
	if req.Identity.Platform == "windows" {
		ext = ".exe"
	}
	want := []struct{ role, p string }{
		{"node-runtime", "bin/node" + ext}, {"go-backend", "bin/tori-server" + ext}, {"node-license", "licenses/node/LICENSE"},
	}
	mapped := make([]FileEvidence, len(want))
	for i, expected := range want {
		r := b.Files[i]
		if !validRow(r) || r.Role != expected.role || r.Path != expected.p || (r.Role == "node-license" && r.Size > maxText) {
			return nil, nil, errors.New("unexpected or aliased backend component path")
		}
		r.Path = req.Identity.BackendDirectory + "/" + r.Path
		mapped[i] = r
	}
	return mapped, append([]string(nil), b.Missing...), nil
}

// Native evidence is our own bounded, exact canonical JSON format; compact
// equality rejects absent bool fields, duplicate keys, case aliases and
// unknown settings including removal commands. No external installer config.
func nativeRows(req Request, raw []byte) (NativeEvidence, error) {
	var e NativeEvidence
	if len(raw) == 0 || len(raw) > maxReceipt || sum(raw) != req.NativeEvidenceSHA256 || noDuplicates(raw) != nil {
		return e, errors.New("native evidence hash/schema mismatch")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&e) != nil {
		return e, errors.New("native evidence schema invalid")
	}
	marshaled, err := json.Marshal(e)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, raw) != nil || !bytes.Equal(compact.Bytes(), marshaled) ||
		e.SchemaVersion != 1 || e.Status != "private-inert-payload-inputs" || e.ReleaseReady ||
		e.Target != req.Identity.Target || e.Version != req.Identity.Version || e.SourceCommit != req.SourceCommit || e.BackendReceiptSHA256 != req.BackendReceiptSHA256 {
		return NativeEvidence{}, errors.New("native evidence must be exact canonical blocked identity")
	}
	root := ""
	expected := map[string]string{req.Identity.Executable: "desktop-executable"}
	if req.Identity.MacOS != nil {
		root = "Tori.app/Contents/Resources/"
		expected[req.Identity.MacOS.InfoPlistPath] = "info-plist"
	}
	expected[root+"LICENSE"] = "source-license"
	expected[root+"THIRD_PARTY_NOTICES.md"] = "third-party-notices"
	expected[root+"SBOM.json"] = "sbom"
	if len(e.Files) != len(expected) {
		return NativeEvidence{}, errors.New("native file inventory incomplete or extra")
	}
	last := ""
	for _, r := range e.Files {
		wantedRole, present := expected[r.Path]
		if !present || !validRow(r) || wantedRole != r.Role || r.Path <= last || (r.Role != "desktop-executable" && r.Size > maxText) {
			return NativeEvidence{}, errors.New("native file role/path/size invalid or unsorted")
		}
		last = r.Path
	}
	return e, nil
}

func expectedOwnership(id stageidentity.Identity, files []FileEvidence) OwnershipPlan {
	var owned OwnershipPlan
	if id.MacOS != nil {
		owned.InstallRoot, owned.PreserveDataRoot = id.MacOS.InstallLocation, id.MacOS.DataRoot
	} else {
		owned.InstallRoot, owned.PreserveDataRoot = id.Windows.InstallRoot, id.Windows.DataRoot
	}
	for _, f := range files {
		rel := f.Path
		if id.MacOS != nil {
			rel = strings.TrimPrefix(rel, id.MacOS.BundleName+"/")
		}
		owned.OwnedFiles = append(owned.OwnedFiles, OwnedFile{Source: f.Path, InstallRelative: rel})
		owned.UninstallOwnedLeaves = append(owned.UninstallOwnedLeaves, rel)
	}
	return owned
}

func plan(req Request, backendRaw, nativeRaw []byte) (Report, error) {
	var out Report
	if err := validateRequest(req); err != nil {
		return out, err
	}
	back, missing, err := backendRows(req, backendRaw)
	if err != nil {
		return out, err
	}
	native, err := nativeRows(req, nativeRaw)
	if err != nil {
		return out, err
	}
	files := append(back, native.Files...)
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	var total int64
	last := ""
	for _, f := range files {
		total += f.Size
		if f.Path <= last || path.IsAbs(f.Path) || path.Clean(f.Path) != f.Path || strings.Contains(f.Path, "\\") ||
			strings.HasPrefix(f.Path, "../") || (req.Identity.MacOS != nil && !strings.HasPrefix(f.Path, req.Identity.MacOS.BundleName+"/")) {
			return out, errors.New("aliased or unsafe payload leaf path")
		}
		last = f.Path
	}
	if total > maxTotal {
		return out, errors.New("payload exceeds private review bound")
	}
	owned := expectedOwnership(req.Identity, files)
	if !reflect.DeepEqual(native.Ownership, owned) {
		return out, errors.New("ownership plan differs from exact Tori-owned payload leaves or enables operations")
	}
	return Report{SchemaVersion: 1, Status: "blocked-incomplete-payload", Target: req.Identity.Target,
		Version: req.Identity.Version, SourceCommit: req.SourceCommit, BackendReceiptSHA256: req.BackendReceiptSHA256,
		NativeEvidenceSHA256: req.NativeEvidenceSHA256, Files: files, Ownership: owned, MissingBackend: missing,
		Unverified: []string{"receipt authenticity and source/compiler provenance", "desktop and backend runtime/ABI/worker operation",
			"complete dependency and native addon closure", "SBOM/license coverage, held assets and redistribution rights",
			"native signature, notarization and installer/upgrade/uninstall ownership enforcement", "release approval"}}, nil
}
