package torirelease

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
)

// Candidate contains no GitHub release or asset IDs: it describes verified
// inputs BEFORE a draft exists. This parser is a structural contract only.
type Candidate struct {
	SchemaVersion      int              `json:"schema_version"`
	Repository         string           `json:"repository"`
	RepositoryID       string           `json:"repository_id"`
	ProductName        string           `json:"product_name"`
	AppID              string           `json:"app_id"`
	Channel            string           `json:"channel"`
	Version            string           `json:"version"`
	BuildVersion       string           `json:"build_version"`
	Tag                string           `json:"tag"`
	ReleaseSequence    string           `json:"release_sequence"`
	SourceCommit       string           `json:"source_commit"`
	SourceTree         string           `json:"source_tree"`
	SourceCIRunID      string           `json:"source_ci_run_id"`
	SourceCIRunAttempt int              `json:"source_ci_run_attempt"`
	BuildRunID         string           `json:"build_run_id"`
	Assets             []CandidateAsset `json:"assets"`
}
type CandidateAsset struct {
	Target          string   `json:"target"`
	Role            string   `json:"role"`
	Filename        string   `json:"filename"`
	SizeBytes       int64    `json:"size_bytes"`
	SHA256          string   `json:"sha256"`
	PlatformSigning string   `json:"platform_signing"`
	Evidence        Evidence `json:"evidence"`
}
type CandidateIntent struct {
	MainCommit, MainTree, SourceVersion, Channel, Tag, SourceCIRunID, BuildRunID, ReleaseSequence string
	SourceCIRunAttempt                                                                            int
}

// Receipt is a binding header for a future independently authenticated native
// build/smoke/signature/SBOM proof. ProofSHA256 is a transcript digest, NOT a
// verification result. The actual producer and proof verifier do not exist yet.
// This schema intentionally lacks any release_ready or passed flag.
type Receipt struct {
	SchemaVersion      int    `json:"schema_version"`
	Kind               string `json:"kind"`
	RepositoryID       string `json:"repository_id"`
	SourceCommit       string `json:"source_commit"`
	SourceTree         string `json:"source_tree"`
	SourceCIRunID      string `json:"source_ci_run_id"`
	SourceCIRunAttempt int    `json:"source_ci_run_attempt"`
	BuildRunID         string `json:"build_run_id"`
	ReleaseSequence    string `json:"release_sequence"`
	Version            string `json:"version"`
	BuildVersion       string `json:"build_version"`
	Tag                string `json:"tag"`
	Channel            string `json:"channel"`
	Target             string `json:"target"`
	ArtifactSHA256     string `json:"artifact_sha256"`
	ArtifactSizeBytes  int64  `json:"artifact_size_bytes"`
	ProofSHA256        string `json:"proof_sha256"`
}

var receiptNames = [5]string{"build", "runtime-smoke", "install-smoke", "platform-signature", "sbom"}

func evidence(e Evidence, n string) string {
	switch n {
	case "build":
		return e.BuildSHA256
	case "runtime-smoke":
		return e.RuntimeSmokeSHA256
	case "install-smoke":
		return e.InstallSmokeSHA256
	case "platform-signature":
		return e.PlatformSignatureSHA256
	case "sbom":
		return e.SBOMSHA256
	}
	return ""
}
func ParseCandidate(raw []byte) (*Candidate, error) {
	var c Candidate
	m, e := object(raw)
	if e != nil {
		return nil, e
	}
	if _, e = exact(m, "schema_version repository repository_id product_name app_id channel version build_version tag release_sequence source_commit source_tree source_ci_run_id source_ci_run_attempt build_run_id assets"); e != nil {
		return nil, e
	}
	a, ok := m["assets"].([]any)
	if !ok {
		return nil, errors.New("expected candidate asset array")
	}
	for _, v := range a {
		am, e := exact(v, "target role filename size_bytes sha256 platform_signing evidence")
		if e != nil {
			return nil, e
		}
		if _, e = exact(am["evidence"], "build_sha256 runtime_smoke_sha256 install_smoke_sha256 platform_signature_sha256 sbom_sha256"); e != nil {
			return nil, e
		}
	}
	if e = json.Unmarshal(raw, &c); e != nil {
		return nil, e
	}
	if e = validateCandidate(&c); e != nil {
		return nil, e
	}
	return &c, nil
}
func validateCandidate(c *Candidate) error {
	if c == nil || c.SchemaVersion != 1 || c.Repository != Repository || c.RepositoryID != RepositoryID || c.ProductName != ProductName || c.AppID != AppID || !digest(c.SourceCommit, 40) || !digest(c.SourceTree, 40) {
		return errors.New("candidate identity mismatch")
	}
	if _, ok := version(c.Version); !ok {
		return errors.New("invalid candidate base version")
	}
	for _, id := range []string{c.ReleaseSequence, c.SourceCIRunID, c.BuildRunID} {
		if _, ok := number(id); !ok {
			return errors.New("invalid candidate run identity")
		}
	}
	if c.SourceCIRunAttempt < 1 || c.SourceCIRunAttempt > 1000 {
		return errors.New("invalid candidate CI attempt")
	}
	build := c.Version
	switch c.Channel {
	case "stable":
	case "preview":
		build += "-preview.g" + c.SourceCommit
	default:
		return errors.New("invalid candidate channel")
	}
	if c.BuildVersion != build || c.Tag != "v"+build || len(c.Assets) < 2 || len(c.Assets) > 4 {
		return errors.New("candidate build identity mismatch")
	}
	targets := map[string]bool{}
	for _, a := range c.Assets {
		ext, s := signing(a.Target)
		if ext == "" || targets[a.Target] || a.Role != "native-installer" || a.Filename != ExpectedFilename(build, a.Target) || a.PlatformSigning != s || a.SizeBytes <= 0 || a.SizeBytes > MaxArtifactBytes || !digest(a.SHA256, 64) {
			return errors.New("invalid candidate artifact identity")
		}
		for _, n := range receiptNames {
			if !digest(evidence(a.Evidence, n), 64) {
				return errors.New("missing candidate evidence hash")
			}
		}
		targets[a.Target] = true
	}
	if !targets["macos-arm64"] || !targets["windows-x64"] {
		return errors.New("missing candidate target")
	}
	return nil
}
func MatchCandidateIntent(c *Candidate, i CandidateIntent) error {
	if e := validateCandidate(c); e != nil {
		return e
	}
	sourceVersion := i.SourceVersion == c.Version || c.Channel == "preview" && i.SourceVersion == c.Version+"-dev"
	if !sourceVersion || c.SourceCommit != i.MainCommit || c.SourceTree != i.MainTree || c.Channel != i.Channel || c.Tag != i.Tag || c.SourceCIRunID != i.SourceCIRunID || c.SourceCIRunAttempt != i.SourceCIRunAttempt || c.BuildRunID != i.BuildRunID || c.ReleaseSequence != i.ReleaseSequence {
		return errors.New("independent main/CI intent mismatch")
	}
	return nil
}
func parseReceipt(raw []byte) (Receipt, error) {
	var r Receipt
	m, e := object(raw)
	if e != nil {
		return r, e
	}
	if _, e = exact(m, "schema_version kind repository_id source_commit source_tree source_ci_run_id source_ci_run_attempt build_run_id release_sequence version build_version tag channel target artifact_sha256 artifact_size_bytes proof_sha256"); e != nil {
		return r, e
	}
	e = json.Unmarshal(raw, &r)
	return r, e
}
func matchReceipt(r Receipt, c *Candidate, a CandidateAsset, n string) error {
	if r.SchemaVersion != 1 || r.Kind != n || r.RepositoryID != c.RepositoryID || r.SourceCommit != c.SourceCommit || r.SourceTree != c.SourceTree || r.SourceCIRunID != c.SourceCIRunID || r.SourceCIRunAttempt != c.SourceCIRunAttempt || r.BuildRunID != c.BuildRunID || r.ReleaseSequence != c.ReleaseSequence || r.Version != c.Version || r.BuildVersion != c.BuildVersion || r.Tag != c.Tag || r.Channel != c.Channel || r.Target != a.Target || r.ArtifactSHA256 != a.SHA256 || r.ArtifactSizeBytes != a.SizeBytes || !digest(r.ProofSHA256, 64) {
		return errors.New("receipt metadata mismatch")
	}
	return nil
}

// The reviewed host must expose owner, device, link count and a stable
// change-time snapshot. This is intentionally fail-closed on hosts whose
// FileInfo.Sys representation does not expose the required metadata.
type hostFileMeta struct {
	uid, dev, ino, nlink uint64
	csec, cnsec          int64
}

func uintField(v reflect.Value, k string) (uint64, bool) {
	f := v.FieldByName(k)
	switch f.Kind() {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return f.Uint(), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if f.Int() >= 0 {
			return uint64(f.Int()), true
		}
	}
	return 0, false
}
func intField(v reflect.Value, k string) (int64, bool) {
	f := v.FieldByName(k)
	switch f.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return f.Int(), true
	}
	return 0, false
}
func hostMeta(fi os.FileInfo) (hostFileMeta, bool) {
	if fi == nil {
		return hostFileMeta{}, false
	}
	v := reflect.ValueOf(fi.Sys())
	if !v.IsValid() {
		return hostFileMeta{}, false
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return hostFileMeta{}, false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return hostFileMeta{}, false
	}
	uid, u := uintField(v, "Uid")
	dev, d := uintField(v, "Dev")
	ino, i := uintField(v, "Ino")
	links, l := uintField(v, "Nlink")
	ct := v.FieldByName("Ctim")
	if !ct.IsValid() {
		ct = v.FieldByName("Ctimespec")
	}
	if ct.Kind() != reflect.Struct {
		return hostFileMeta{}, false
	}
	sec, a := intField(ct, "Sec")
	nsec, b := intField(ct, "Nsec")
	return hostFileMeta{uid, dev, ino, links, sec, nsec}, u && d && i && l && a && b && nsec >= 0 && nsec < 1000000000
}
func controlled(fi os.FileInfo) bool {
	m, ok := hostMeta(fi)
	return ok && os.Geteuid() >= 0 && m.uid == uint64(os.Geteuid()) && fi.Mode().Perm()&0022 == 0 && fi.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) == 0
}
func safeFile(fi os.FileInfo) bool {
	m, ok := hostMeta(fi)
	return ok && fi.Mode().IsRegular() && controlled(fi) && m.nlink == 1
}
func safeDirectory(fi os.FileInfo) bool {
	return controlled(fi) && fi.IsDir()
}
func sameSnapshot(a, b os.FileInfo) bool {
	ma, oka := hostMeta(a)
	mb, okb := hostMeta(b)
	return oka && okb && ma == mb && os.SameFile(a, b) && a.Mode() == b.Mode() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}
func sameFile(a, b os.FileInfo) bool { return safeFile(a) && safeFile(b) && sameSnapshot(a, b) }
func sameDirectory(a, b os.FileInfo) bool {
	return safeDirectory(a) && safeDirectory(b) && sameSnapshot(a, b)
}
func canonicalAbsolute(p string) bool {
	abs, e := filepath.Abs(p)
	if e != nil || abs != p || filepath.Clean(p) != p || filepath.Dir(p) == p {
		return false
	}
	resolved, e := filepath.EvalSymlinks(p)
	return e == nil && resolved == p
}
func readExact(root *os.Root, path string, initial os.FileInfo, size, max int64, expected string, capture bool) ([]byte, error) {
	// Confined descriptor-root read, checked against BEFORE-all-reads inventory.
	a, e := root.Lstat(path)
	if e != nil || !sameFile(initial, a) || a.Size() <= 0 || a.Size() > max || size >= 0 && a.Size() != size {
		return nil, errors.New("invalid candidate file metadata or changed inventory")
	}
	f, e := root.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := f.Stat()
	if e != nil || !sameFile(a, b) {
		return nil, errors.New("candidate file changed before read")
	}
	h := sha256.New()
	var data []byte
	if capture {
		data, e = io.ReadAll(io.LimitReader(f, max+1))
		if e == nil {
			_, e = h.Write(data)
		}
		if int64(len(data)) != a.Size() {
			return nil, errors.New("receipt size mismatch")
		}
	} else {
		var n int64
		n, e = io.Copy(h, io.LimitReader(f, max+1))
		if n != a.Size() {
			return nil, errors.New("artifact size mismatch")
		}
	}
	if e != nil || hex.EncodeToString(h.Sum(nil)) != expected {
		return nil, errors.New("candidate digest mismatch")
	}
	b, e = f.Stat()
	if e != nil || !sameFile(a, b) {
		return nil, errors.New("candidate file changed during read")
	}
	b, e = root.Lstat(path)
	if e != nil || !sameFile(a, b) {
		return nil, errors.New("candidate path changed")
	}
	return data, nil
}
func inventory(root *os.Root, path string, want map[string]bool) (map[string]os.FileInfo, error) {
	a, e := root.Lstat(path)
	if e != nil || !safeDirectory(a) {
		return nil, errors.New("candidate directory not owner-controlled")
	}
	d, e := root.Open(path)
	if e != nil {
		return nil, e
	}
	defer d.Close()
	opened, e := d.Stat()
	if e != nil || !sameDirectory(a, opened) {
		return nil, errors.New("candidate directory changed on open")
	}
	rows, e := d.ReadDir(len(want) + 1)
	if e != nil && e != io.EOF {
		return nil, e
	}
	if len(rows) != len(want) {
		return nil, errors.New("candidate inventory mismatch")
	}
	out := map[string]os.FileInfo{path: a}
	for _, r := range rows {
		dir, ok := want[r.Name()]
		if !ok || r.Type()&os.ModeSymlink != 0 || r.IsDir() != dir || !dir && !r.Type().IsRegular() {
			return nil, errors.New("unexpected candidate file or directory")
		}
		name := filepath.Join(path, r.Name())
		st, e := root.Lstat(name)
		if e != nil || dir && !safeDirectory(st) || !dir && !safeFile(st) {
			return nil, errors.New("candidate entry ownership or link metadata rejected")
		}
		out[name] = st
	}
	after, e1 := d.Stat()
	named, e2 := root.Lstat(path)
	if e1 != nil || e2 != nil || !sameDirectory(a, after) || !sameDirectory(a, named) {
		return nil, errors.New("candidate directory changed during inventory")
	}
	return out, nil
}
func fullInventory(root *os.Root, c *Candidate) (map[string]os.FileInfo, error) {
	want := map[string]bool{}
	for _, a := range c.Assets {
		want[a.Target] = true
		want[a.Filename] = false
	}
	all, e := inventory(root, ".", want)
	if e != nil {
		return nil, e
	}
	for _, a := range c.Assets {
		w := map[string]bool{}
		for _, n := range receiptNames {
			w[n+".json"] = false
		}
		sub, e := inventory(root, a.Target, w)
		if e != nil {
			return nil, e
		}
		if !sameDirectory(all[a.Target], sub[a.Target]) {
			return nil, errors.New("target directory changed across inventory")
		}
		for p, st := range sub {
			all[p] = st
		}
	}
	// A candidate must be on one device with no repeated inode identity.
	// This does not attest against hostile mount or same-user ancestor races.
	m, ok := hostMeta(all["."])
	if !ok {
		return nil, errors.New("candidate root identity unavailable")
	}
	seen := map[uint64]bool{}
	for _, st := range all {
		s, ok := hostMeta(st)
		if !ok || s.dev != m.dev || seen[s.ino] {
			return nil, errors.New("candidate device or inode alias")
		}
		seen[s.ino] = true
	}
	return all, nil
}

func sameInventory(before, after map[string]os.FileInfo) bool {
	if len(before) != len(after) {
		return false
	}
	for p, st := range before {
		if st.IsDir() {
			if !sameDirectory(st, after[p]) {
				return false
			}
		} else if !sameFile(st, after[p]) {
			return false
		}
	}
	return true
}

// CandidateStructureResult is deliberately non-authorizing. Even if all bytes
// match, no native platform verifier, signed producer or runtime/install test
// result has been authenticated by these structural checks.
type CandidateStructureResult struct {
	StructureAndBytesMatch bool `json:"structure_and_bytes_match"`
	NativeProducerVerified bool `json:"native_producer_verified"`
	ReleaseReady           bool `json:"release_ready"`
}

func VerifyCandidateStructure(c *Candidate, i CandidateIntent, dir string) (CandidateStructureResult, error) {
	var result CandidateStructureResult
	if c == nil {
		return result, errors.New("candidate identity unavailable")
	}
	private := *c
	private.Assets = append([]CandidateAsset(nil), c.Assets...)
	c = &private
	if e := MatchCandidateIntent(c, i); e != nil {
		return result, e
	}
	if !canonicalAbsolute(dir) {
		return result, errors.New("candidate root must be canonical absolute path")
	}
	parentPath, name := filepath.Dir(dir), filepath.Base(dir)
	if !canonicalAbsolute(parentPath) {
		return result, errors.New("candidate parent alias rejected")
	}
	parent, e := os.OpenRoot(parentPath)
	if e != nil {
		return result, e
	}
	defer parent.Close()
	parentBefore, e := parent.Lstat(".")
	if e != nil || !safeDirectory(parentBefore) {
		return result, errors.New("candidate parent not owner-controlled")
	}
	rootBefore, e := parent.Lstat(name)
	if e != nil || !safeDirectory(rootBefore) {
		return result, errors.New("candidate root not owner-controlled")
	}
	root, e := parent.OpenRoot(name)
	if e != nil {
		return result, e
	}
	defer root.Close()
	before, e := fullInventory(root, c)
	if e != nil {
		return result, e
	}
	if !sameDirectory(rootBefore, before["."]) {
		return result, errors.New("candidate root changed on open")
	}
	for _, a := range c.Assets {
		if _, e = readExact(root, a.Filename, before[a.Filename], a.SizeBytes, MaxArtifactBytes, a.SHA256, false); e != nil {
			return result, e
		}
		for _, n := range receiptNames {
			path := filepath.Join(a.Target, n+".json")
			raw, e := readExact(root, path, before[path], -1, MaxManifestBytes, evidence(a.Evidence, n), true)
			if e != nil {
				return result, e
			}
			r, e := parseReceipt(raw)
			if e != nil {
				return result, e
			}
			if e = matchReceipt(r, c, a, n); e != nil {
				return result, e
			}
		}
	}
	after, e := fullInventory(root, c)
	if e != nil || !sameInventory(before, after) {
		return result, errors.New("candidate file/directory inventory changed after verification")
	}
	parentAfter, e1 := parent.Lstat(".")
	rootAfter, e2 := parent.Lstat(name)
	absoluteParent, e3 := os.Lstat(parentPath)
	absoluteRoot, e4 := os.Lstat(dir)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || !sameDirectory(parentBefore, parentAfter) || !sameDirectory(parentBefore, absoluteParent) ||
		!sameDirectory(rootBefore, rootAfter) || !sameDirectory(rootBefore, absoluteRoot) || !canonicalAbsolute(parentPath) || !canonicalAbsolute(dir) {
		return result, errors.New("candidate parent/root changed during verification")
	}
	result.StructureAndBytesMatch = true
	return result, nil
}
