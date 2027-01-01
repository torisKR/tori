// Package torirelease verifies signed release metadata. It does not sign,
// download, execute or publish installers; platform proof is independent.
package torirelease

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	Repository             = "torisKR/tori"
	RepositoryID           = "1518362903"
	ProductName            = "Tori"
	AppID                  = "com.toris.tori.native"
	ManifestFilename       = "tori-release-manifest.json"
	SignatureDomain        = "TORI-RELEASE-MANIFEST-V1\x00"
	MaxArtifactBytes int64 = 4 << 30
	MaxManifestBytes       = 128 << 10
	maxID                  = 9007199254740991
)

type Evidence struct {
	BuildSHA256             string `json:"build_sha256"`
	RuntimeSmokeSHA256      string `json:"runtime_smoke_sha256"`
	InstallSmokeSHA256      string `json:"install_smoke_sha256"`
	PlatformSignatureSHA256 string `json:"platform_signature_sha256"`
	SBOMSHA256              string `json:"sbom_sha256"`
}
type Asset struct {
	Target          string   `json:"target"`
	Role            string   `json:"role"`
	Filename        string   `json:"filename"`
	SizeBytes       int64    `json:"size_bytes"`
	SHA256          string   `json:"sha256"`
	AssetID         string   `json:"asset_id"`
	ReleaseURL      string   `json:"release_url"`
	PlatformSigning string   `json:"platform_signing"`
	Evidence        Evidence `json:"evidence"`
}
type Payload struct {
	SchemaVersion      int     `json:"schema_version"`
	Repository         string  `json:"repository"`
	RepositoryID       string  `json:"repository_id"`
	ProductName        string  `json:"product_name"`
	AppID              string  `json:"app_id"`
	Channel            string  `json:"channel"`
	Version            string  `json:"version"`
	BuildVersion       string  `json:"build_version"`
	Tag                string  `json:"tag"`
	ReleaseSequence    string  `json:"release_sequence"`
	SourceCommit       string  `json:"source_commit"`
	SourceTree         string  `json:"source_tree"`
	SourceCIRunID      string  `json:"source_ci_run_id"`
	SourceCIRunAttempt int     `json:"source_ci_run_attempt"`
	BuildRunID         string  `json:"build_run_id"`
	ReleaseID          string  `json:"release_id"`
	Assets             []Asset `json:"assets"`
}
type Envelope struct {
	SchemaVersion int    `json:"schema_version"`
	KeyID         string `json:"key_id"`
	Payload       string `json:"payload"`
	Signature     string `json:"signature"`
}

// Strict JSON: reject duplicate names, malformed UTF-8, trailing values,
// and resource-exhausting nesting before typed decoding.
func walk(d *json.Decoder, depth int, budget *int) (any, error) {
	if depth > 16 || *budget <= 0 {
		return nil, errors.New("JSON resource limit")
	}
	*budget--
	t, e := d.Token()
	if e != nil {
		return nil, e
	}
	switch t {
	case json.Delim('{'):
		m := map[string]any{}
		for d.More() {
			k, e := d.Token()
			if e != nil {
				return nil, e
			}
			s, ok := k.(string)
			if !ok {
				return nil, errors.New("invalid object key")
			}
			if _, ok = m[s]; ok {
				return nil, errors.New("duplicate object key")
			}
			v, e := walk(d, depth+1, budget)
			if e != nil {
				return nil, e
			}
			m[s] = v
		}
		t, e = d.Token()
		if e != nil || t != json.Delim('}') {
			return nil, errors.New("invalid object")
		}
		return m, nil
	case json.Delim('['):
		a := []any{}
		for d.More() {
			v, e := walk(d, depth+1, budget)
			if e != nil {
				return nil, e
			}
			a = append(a, v)
		}
		t, e = d.Token()
		if e != nil || t != json.Delim(']') {
			return nil, errors.New("invalid array")
		}
		return a, nil
	case json.Delim('}'), json.Delim(']'):
		return nil, errors.New("unexpected delimiter")
	default:
		return t, nil
	}
}
func object(raw []byte) (map[string]any, error) {
	if len(raw) == 0 || len(raw) > MaxManifestBytes || !utf8.Valid(raw) {
		return nil, errors.New("manifest length or encoding")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	budget := 8192
	v, e := walk(d, 0, &budget)
	if e != nil {
		return nil, e
	}
	if _, e = d.Token(); e != io.EOF {
		return nil, errors.New("trailing JSON")
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("expected object")
	}
	return m, nil
}
func exact(v any, keys string) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("expected object")
	}
	ks := strings.Fields(keys)
	if len(m) != len(ks) {
		return nil, errors.New("object field set mismatch")
	}
	for _, k := range ks {
		if x, ok := m[k]; !ok || x == nil {
			return nil, fmt.Errorf("missing field %s", k)
		}
	}
	return m, nil
}
func parseEnvelope(raw []byte) (Envelope, error) {
	var e Envelope
	m, err := object(raw)
	if err != nil {
		return e, err
	}
	if _, err = exact(m, "schema_version key_id payload signature"); err != nil {
		return e, err
	}
	err = json.Unmarshal(raw, &e)
	return e, err
}
func parsePayload(raw []byte) (Payload, error) {
	var p Payload
	m, e := object(raw)
	if e != nil {
		return p, e
	}
	if _, e = exact(m, "schema_version repository repository_id product_name app_id channel version build_version tag release_sequence source_commit source_tree source_ci_run_id source_ci_run_attempt build_run_id release_id assets"); e != nil {
		return p, e
	}
	as, ok := m["assets"].([]any)
	if !ok {
		return p, errors.New("assets array required")
	}
	for _, a := range as {
		am, e := exact(a, "target role filename size_bytes sha256 asset_id release_url platform_signing evidence")
		if e != nil {
			return p, e
		}
		if _, e = exact(am["evidence"], "build_sha256 runtime_smoke_sha256 install_smoke_sha256 platform_signature_sha256 sbom_sha256"); e != nil {
			return p, e
		}
	}
	if e = json.Unmarshal(raw, &p); e != nil {
		return p, e
	}
	return p, ValidatePayload(&p)
}
func digest(s string, n int) bool {
	if len(s) != n || strings.Trim(s, "0") == "" {
		return false
	}
	_, e := hex.DecodeString(s)
	return e == nil && s == strings.ToLower(s)
}
func sha(raw []byte) string { v := sha256.Sum256(raw); return hex.EncodeToString(v[:]) }
func canonicalB64(s string) ([]byte, error) {
	if len(s) > MaxManifestBytes {
		return nil, errors.New("base64 length")
	}
	b, e := base64.StdEncoding.Strict().DecodeString(s)
	if e != nil || base64.StdEncoding.EncodeToString(b) != s {
		return nil, errors.New("noncanonical base64")
	}
	return b, nil
}

// validTrustAnchor rejects noncanonical encoded field coordinates and all
// canonical low-order Edwards25519 points before the standard verifier.
// Otherwise an identity public key and R=identity,S=0 satisfy the group
// equation for arbitrary messages. The high bit is the x-sign, not y.
// The two order-8 y coordinates solve d*y^4+2*y^2-1=0; masking the sign
// covers both x signs. This is NOT a substitute for independently generated,
// reviewed and compiled-in prime-subgroup release trust keys.
func validTrustAnchor(pub ed25519.PublicKey) bool {
	if len(pub) != ed25519.PublicKeySize {
		return false
	}
	var y, p [32]byte
	copy(y[:], pub)
	y[31] &= 0x7f
	for i := range p {
		p[i] = 0xff
	}
	p[0] = 0xed
	p[31] = 0x7f // 2^255-19 in little-endian form
	less := false
	for i := 31; i >= 0; i-- {
		if y[i] < p[i] {
			less = true
			break
		}
		if y[i] > p[i] {
			return false
		}
	}
	if !less {
		return false
	}
	switch hex.EncodeToString(y[:]) {
	case "0000000000000000000000000000000000000000000000000000000000000000",
		"0100000000000000000000000000000000000000000000000000000000000000",
		"ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
		"26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
		"c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a":
		return false
	}
	return true
}

// verifyEnvelopeDomain is shared by the separately specified signed formats.
// Domain is a fixed internal caller constant, never part of remote input.
func verifyEnvelopeDomain(raw []byte, pub ed25519.PublicKey, domain string) ([]byte, error) {
	if len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("trusted release key unavailable")
	}
	// Snapshot the public anchor before binding the key ID and verifying.
	pub = append(ed25519.PublicKey(nil), pub...)
	if !validTrustAnchor(pub) {
		return nil, errors.New("invalid or low-order trusted release key")
	}
	if domain == "" {
		return nil, errors.New("missing signature domain")
	}
	e, err := parseEnvelope(raw)
	if err != nil {
		return nil, err
	}
	if e.SchemaVersion != 1 || !digest(e.KeyID, 64) || e.KeyID != sha(pub) {
		return nil, errors.New("envelope identity mismatch")
	}
	payload, err := canonicalB64(e.Payload)
	if err != nil {
		return nil, err
	}
	sig, err := canonicalB64(e.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, errors.New("invalid signature encoding")
	}
	if !ed25519.Verify(pub, append([]byte(domain), payload...), sig) {
		return nil, errors.New("signature invalid")
	}
	return payload, nil
}

// VerifyEnvelope requires an independently supplied trusted public key.
// Production callers must use a compiled-in reviewed key, never a key
// from input or environment. Signature domain and raw JSON bytes are exact.
func VerifyEnvelope(raw []byte, pub ed25519.PublicKey) (*Payload, error) {
	payload, err := verifyEnvelopeDomain(raw, pub, SignatureDomain)
	if err != nil {
		return nil, err
	}
	p, err := parsePayload(payload)
	if err != nil {
		return nil, err
	}
	return &p, nil
}
func number(s string) (uint64, bool) {
	if len(s) == 0 || len(s) > 16 || s[0] == '0' {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	v, e := strconv.ParseUint(s, 10, 64)
	return v, e == nil && v > 0 && v <= maxID
}
func version(s string) ([3]uint64, bool) {
	var v [3]uint64
	a := strings.Split(s, ".")
	if len(a) != 3 {
		return v, false
	}
	for i, x := range a {
		if x == "0" {
			continue
		}
		n, ok := number(x)
		if !ok || n > 65535 {
			return v, false
		}
		v[i] = n
	}
	return v, v != [3]uint64{}
}
func compare(a, b [3]uint64) int {
	for i := range a {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}
func signing(target string) (string, string) {
	switch target {
	case "macos-arm64", "macos-x86_64":
		return "dmg", "apple-developer-id-notarized"
	case "windows-x64", "windows-arm64":
		return "exe", "windows-authenticode"
	default:
		return "", ""
	}
}
func ExpectedFilename(build, target string) string {
	ext, _ := signing(target)
	if ext == "" {
		return ""
	}
	return "Tori-" + build + "-" + target + "." + ext
}
func AssetURL(tag, name string) string {
	return "https://github.com/" + Repository + "/releases/download/" + tag + "/" + name
}
func ValidatePayload(p *Payload) error {
	if p == nil || p.SchemaVersion != 1 || p.Repository != Repository || p.RepositoryID != RepositoryID || p.ProductName != ProductName || p.AppID != AppID {
		return errors.New("release identity mismatch")
	}
	if _, ok := version(p.Version); !ok {
		return errors.New("invalid base version")
	}
	if !digest(p.SourceCommit, 40) || !digest(p.SourceTree, 40) {
		return errors.New("invalid source identity")
	}
	for _, id := range []string{p.ReleaseSequence, p.SourceCIRunID, p.BuildRunID, p.ReleaseID} {
		if _, ok := number(id); !ok {
			return errors.New("invalid release/run identity")
		}
	}
	if p.SourceCIRunAttempt < 1 || p.SourceCIRunAttempt > 1000 {
		return errors.New("invalid run attempt")
	}
	build := p.Version
	switch p.Channel {
	case "stable":
	case "preview":
		build += "-preview.g" + p.SourceCommit
	default:
		return errors.New("invalid channel")
	}
	if p.BuildVersion != build || p.Tag != "v"+build {
		return errors.New("nonimmutable release version/tag")
	}
	if len(p.Assets) < 2 || len(p.Assets) > 4 {
		return errors.New("invalid asset count")
	}
	targets := map[string]bool{}
	ids := map[string]bool{}
	for _, a := range p.Assets {
		ext, s := signing(a.Target)
		if ext == "" || targets[a.Target] || a.Role != "native-installer" || a.Filename != ExpectedFilename(build, a.Target) || a.PlatformSigning != s || a.ReleaseURL != AssetURL(p.Tag, a.Filename) || a.SizeBytes <= 0 || a.SizeBytes > MaxArtifactBytes || !digest(a.SHA256, 64) {
			return errors.New("asset identity or signing policy rejected")
		}
		if _, ok := number(a.AssetID); !ok || ids[a.AssetID] {
			return errors.New("invalid or duplicate asset ID")
		}
		for _, v := range []string{a.Evidence.BuildSHA256, a.Evidence.RuntimeSmokeSHA256, a.Evidence.InstallSmokeSHA256, a.Evidence.PlatformSignatureSHA256, a.Evidence.SBOMSHA256} {
			if !digest(v, 64) {
				return errors.New("missing evidence digest")
			}
		}
		targets[a.Target] = true
		ids[a.AssetID] = true
	}
	if !targets["macos-arm64"] || !targets["windows-x64"] {
		return errors.New("required platform absent")
	}
	return nil
}

// Installed is trusted local install identity; not supplied by a remote manifest.
type Installed struct{ Channel, Version, ReleaseSequence, SourceCommit string }

// CheckUpdate checks only metadata ordering. It never authorizes installation.
func CheckUpdate(p *Payload, i Installed, target string) (Asset, error) {
	if e := ValidatePayload(p); e != nil {
		return Asset{}, e
	}
	old, ok := version(i.Version)
	if !ok || i.Channel != p.Channel || !digest(i.SourceCommit, 40) || i.SourceCommit == p.SourceCommit {
		return Asset{}, errors.New("invalid current identity or channel/source change")
	}
	n, ok := number(i.ReleaseSequence)
	m, _ := number(p.ReleaseSequence)
	if !ok || n >= m {
		return Asset{}, errors.New("stale release sequence")
	}
	v, _ := version(p.Version)
	c := compare(v, old)
	if c < 0 || (p.Channel == "stable" && c == 0) {
		return Asset{}, errors.New("non-upgrade version")
	}
	for _, a := range p.Assets {
		if a.Target == target {
			return a, nil
		}
	}
	return Asset{}, errors.New("target unavailable")
}

// Intent must come from an independently verified official CI/main/tag source.
type Intent struct {
	MainCommit, MainTree, PeeledTagCommit, SourceVersion, Channel, Tag, ReleaseID, SourceCIRunID, BuildRunID, ReleaseSequence string
	SourceCIRunAttempt                                                                                                        int
}

func MatchIntent(p *Payload, i Intent) error {
	if e := ValidatePayload(p); e != nil {
		return e
	}
	sourceVer := i.SourceVersion == p.Version || (p.Channel == "preview" && i.SourceVersion == p.Version+"-dev")
	if !sourceVer || p.SourceCommit != i.MainCommit || p.SourceCommit != i.PeeledTagCommit || p.SourceTree != i.MainTree || p.Channel != i.Channel || p.Tag != i.Tag || p.ReleaseID != i.ReleaseID || p.SourceCIRunID != i.SourceCIRunID || p.BuildRunID != i.BuildRunID || p.ReleaseSequence != i.ReleaseSequence || p.SourceCIRunAttempt != i.SourceCIRunAttempt {
		return errors.New("independent CI/source/tag intent mismatch")
	}
	return nil
}

type ReleaseAsset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	SizeBytes   int64  `json:"size_bytes"`
	SHA256      string `json:"sha256"`
	State       string `json:"state"`
	DownloadURL string `json:"download_url"`
}
type Release struct {
	Repository   string         `json:"repository"`
	RepositoryID string         `json:"repository_id"`
	ID           string         `json:"id"`
	Tag          string         `json:"tag"`
	PeeledCommit string         `json:"peeled_commit"`
	Draft        bool           `json:"draft"`
	Prerelease   bool           `json:"prerelease"`
	Assets       []ReleaseAsset `json:"assets"`
}

// matchRelease must receive records fetched independently from the exact official
// repository, with an independently peeled tag. Input digests are not trusted
// merely because a release manifest describes them.
func matchRelease(p *Payload, raw []byte, r Release, expectDraft bool) error {
	if e := ValidatePayload(p); e != nil {
		return e
	}
	if len(raw) == 0 || len(raw) > MaxManifestBytes || r.Repository != Repository || r.RepositoryID != RepositoryID || r.ID != p.ReleaseID || r.Tag != p.Tag || r.PeeledCommit != p.SourceCommit || r.Draft != expectDraft || r.Prerelease != (p.Channel == "preview") || len(r.Assets) != len(p.Assets)+1 {
		return errors.New("release metadata mismatch")
	}
	if e, err := parseEnvelope(raw); err != nil || e.SchemaVersion != 1 {
		return errors.New("invalid manifest envelope")
	}
	expected := map[string]ReleaseAsset{}
	for _, a := range p.Assets {
		expected[a.Filename] = ReleaseAsset{ID: a.AssetID, Name: a.Filename, SizeBytes: a.SizeBytes, SHA256: a.SHA256, State: "uploaded", DownloadURL: a.ReleaseURL}
	}
	ids := map[string]bool{}
	seen := map[string]bool{}
	for _, a := range r.Assets {
		if _, ok := number(a.ID); !ok || ids[a.ID] || seen[a.Name] {
			return errors.New("duplicate or invalid release asset")
		}
		ids[a.ID] = true
		seen[a.Name] = true
		if a.Name == ManifestFilename {
			if a.State != "uploaded" || a.SizeBytes != int64(len(raw)) || a.SHA256 != sha(raw) || a.DownloadURL != AssetURL(p.Tag, ManifestFilename) {
				return errors.New("manifest asset metadata mismatch")
			}
			continue
		}
		e, ok := expected[a.Name]
		if !ok || a != e {
			return errors.New("installer/release metadata mismatch")
		}
	}
	if !seen[ManifestFilename] {
		return errors.New("manifest missing")
	}
	for n := range expected {
		if !seen[n] {
			return errors.New("installer missing")
		}
	}
	return nil
}

var cdnPath = regexp.MustCompile(`^/github-production-release-asset(?:-2e65be)?/1518362903/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func exactReleaseURL(s string) bool {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || u.Opaque != "" || u.ForceQuery {
		return false
	}
	path := strings.TrimPrefix(u.Path, "/"+Repository+"/releases/download/")
	a := strings.Split(path, "/")
	if path == u.Path || len(a) != 2 || !strings.HasPrefix(a[0], "v") {
		return false
	}
	build := a[0][1:]
	v, source, preview := strings.Cut(build, "-preview.g")
	if _, ok := version(v); !ok || preview && !digest(source, 40) {
		return false
	}
	if a[1] != ManifestFilename {
		ok := false
		for _, t := range []string{"macos-arm64", "macos-x86_64", "windows-x64", "windows-arm64"} {
			ok = ok || a[1] == ExpectedFilename(build, t)
		}
		if !ok {
			return false
		}
	}
	return s == AssetURL(a[0], a[1])
}

// CheckReleaseRedirect is a one-hop allowlist only; do not forward any
// credentials or cookies. An unrecognized CDN route fails closed. The caller
// must still verify signed digest and size after download, and never execute it.
func CheckReleaseRedirect(expected, from, to string) error {
	if expected != from || !exactReleaseURL(expected) || len(to) > 8192 || strings.ContainsAny(to, "\r\n\x00#") {
		return errors.New("redirect source rejected")
	}
	u, e := url.Parse(to)
	if e != nil || u.Scheme != "https" || u.Host != "release-assets.githubusercontent.com" || u.User != nil || u.Fragment != "" || u.RawPath != "" || u.Opaque != "" || !cdnPath.MatchString(u.Path) {
		return errors.New("redirect destination rejected")
	}
	return nil
}

// VerifyRelease is the combined signature, independent CI/source intent and
// official release metadata check. It is metadata verification only, not a
// native installer signature, runtime smoke or publication authorization.
func VerifyRelease(raw []byte, pub ed25519.PublicKey, r Release, intent Intent, expectDraft bool) (*Payload, error) {
	p, e := VerifyEnvelope(raw, pub)
	if e != nil {
		return nil, e
	}
	if e = MatchIntent(p, intent); e != nil {
		return nil, e
	}
	if e = matchRelease(p, raw, r, expectDraft); e != nil {
		return nil, e
	}
	return p, nil
}
