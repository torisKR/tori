// Package toriupdate checks signed stable Tori release metadata. It does not
// install updates, start a process, read user data, or poll in the background.
package toriupdate

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Status string

const (
	SignedCandidate              Status = "signed_candidate"
	Current                      Status = "current"
	VerificationFailed           Status = "verification_failed"
	TrustUnavailable             Status = "trust_unavailable"
	InstalledIdentityUnavailable Status = "installed_identity_unavailable"
	Unsupported                  Status = "unsupported"
)
const (
	api             = "https://api.github.com/repos/torisKR/tori"
	download        = "https://github.com/torisKR/tori/releases/download/"
	repository      = "torisKR/tori"
	repositoryID    = "1518362903"
	productName     = "Tori"
	appID           = "com.toris.tori.native"
	manifestName    = "tori-release-manifest.json"
	domain          = "TORI-RELEASE-MANIFEST-V1\x00"
	installedDomain = "TORI-INSTALLED-BUILD-IDENTITY-V1\x00"
	// A future reviewed release must embed the approved public key here. Do not
	// accept keys from release responses, settings, env, or command-line flags.
	productionPublicKey = ""
	maxManifest         = 128 << 10
	maxAPI              = 1 << 20
	maxID               = 9007199254740991
	maxArtifact         = 4 << 30
)

type LocalBuild struct {
	ProductName, AppID, Version, Target string
	NativeIdentityVerified              bool
	// Explicit manual opt-in for the already signed installed preview channel.
	// False selects stable only; true never changes a stable installation channel.
	PreviewOptIn bool
	// The future reviewed packager must bind the separate signed pre-package
	// build identity to the actual native executable. The final release
	// envelope includes post-build installer hashes/GitHub IDs and cannot
	// be embedded inside the installer it hashes. Bundle version alone is
	// never channel/sequence/source evidence. No producer exists in preview.
	SignedInstalledIdentity []byte
	PreviousObservation     Result
}
type Result struct {
	Status      Status
	Version     string
	asset       *asset
	observation *verifiedObservation
}
type releaseIdentity struct {
	Version                                                                         [3]int64
	Sequence                                                                        int64
	Channel, BuildVersion, Tag, SourceCommit, SourceTree, SourceCIRunID, BuildRunID string
	SourceCIRunAttempt                                                              int64
	PayloadSHA256                                                                   string
}
type verifiedObservation struct {
	InstalledPayloadSHA256, KeyID, Target string
	Release                               releaseIdentity
}

// This receipt is available only from a successful signed metadata check.
// It remains process-local, never a durable anti-rollback installation claim.
func (r Result) HasVerifiedObservation() bool { return r.observation != nil }

// No approved immutable pre-package local identity producer is wired yet.
// Do not load arbitrary package/config/environment-supplied bytes. An actual
// reviewed producer must bind the signed build identity to the local native
// executable and platform signature. The final release envelope is separate.
func ReviewedInstalledBuildIdentity() []byte { return nil }

type asset struct {
	name, id, digest, target, releaseURL string
	size                                 int64
}

// InstallReady remains false even after byte verification: native signature,
// signed local build identity, installer ownership and isolated installation
// proof are separate, mandatory gates. No caller may use this as install permission.
func (r Result) InstallReady() bool { return false }

// VerifyArtifact supports a future explicitly requested download into a new
// owned private staging area. It only verifies a bounded byte stream, and
// does not create files, fetch a URL, open or execute the installer.
func (r Result) VerifyArtifact(src io.Reader) error {
	if r.Status != SignedCandidate || r.asset == nil || src == nil {
		return errors.New("no verified candidate")
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(src, r.asset.size+1))
	if err != nil || n != r.asset.size || hex.EncodeToString(h.Sum(nil)) != r.asset.digest {
		return errors.New("artifact verification failed")
	}
	return nil
}
func TrustConfigured() bool { return validPublicKey(trustedKey()) }

// The reviewed trust anchor must be a canonical Ed25519 point encoding,
// not one of the known low-order y-coordinates (both sign bits denied).
// This is a narrow additional anchor check, not a full subgroup validator.
func validPublicKey(key ed25519.PublicKey) bool {
	if len(key) != ed25519.PublicKeySize {
		return false
	}
	y := append([]byte(nil), key...)
	y[31] &= 0x7f
	p := bytes.Repeat([]byte{0xff}, 32)
	p[0] = 0xed
	p[31] = 0x7f
	canonical := false
	for n := 31; n >= 0; n-- {
		if y[n] < p[n] {
			canonical = true
			break
		}
		if y[n] > p[n] {
			return false
		}
	}
	if !canonical {
		return false
	}
	v := hex.EncodeToString(y)
	switch v {
	case strings.Repeat("00", 32), "01" + strings.Repeat("00", 31), "ec" + strings.Repeat("ff", 30) + "7f",
		"26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
		"c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a":
		return false
	}
	return true
}

func trustedKey() ed25519.PublicKey {
	b, err := hex.DecodeString(productionPublicKey)
	if err != nil || !validHex(productionPublicKey, 64) || !validPublicKey(ed25519.PublicKey(b)) {
		return nil
	}
	return ed25519.PublicKey(b)
}
func CheckOfficial(ctx context.Context, local LocalBuild) Result {
	if !supported(local) {
		return Result{Status: Unsupported}
	}
	key := trustedKey()
	if !validPublicKey(key) {
		return Result{Status: TrustUnavailable}
	}
	if _, ok := installedIdentity(local, key); !ok {
		return Result{Status: InstalledIdentityUnavailable}
	}
	tr := &http.Transport{
		Proxy: nil, DialContext: (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: -1}).DialContext,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: 4 * time.Second, ResponseHeaderTimeout: 5 * time.Second,
		DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 64 << 10,
	}
	defer tr.CloseIdleConnections()
	return check(ctx, local, key, tr)
}
func supported(l LocalBuild) bool {
	_, ok := version(l.Version)
	_, _, targetOK := platform(l.Target)
	return l.NativeIdentityVerified && l.ProductName == productName && l.AppID == appID && ok && targetOK
}
func check(ctx context.Context, l LocalBuild, key ed25519.PublicKey, tr http.RoundTripper) Result {
	fail := Result{Status: VerificationFailed}
	if !supported(l) {
		return Result{Status: Unsupported}
	}
	if !validPublicKey(key) {
		return Result{Status: TrustUnavailable}
	}
	installed, ok := installedIdentity(l, key)
	if !ok {
		return Result{Status: InstalledIdentityUnavailable}
	}
	prior := l.PreviousObservation.observation
	if prior != nil && (prior.InstalledPayloadSHA256 != installed.PayloadSHA256 || prior.KeyID != digestBytes(key) || prior.Target != l.Target) {
		return fail
	}
	if ctx == nil || tr == nil {
		return fail
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	client := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	repo, ok := getJSON(ctx, client, api)
	if !ok || idNumber(repo["id"]) != repositoryID || str(repo, "full_name") != repository || str(repo, "url") != api {
		return fail
	}
	var found publishedCandidate
	if installed.Channel == "preview" {
		found, ok = discoverPreview(ctx, client, l.Target, key)
	} else {
		rel, seen := getJSON(ctx, client, api+"/releases/latest")
		if !seen {
			return fail
		}
		found, ok = verifyPublishedMetadata(ctx, client, rel, "stable", l.Target, key)
	}
	if !ok || found.selected == nil || found.identity.Channel != installed.Channel {
		return fail
	}
	if !verifyOfficialSource(ctx, client, found.payload, found.identity.Tag) {
		return fail
	}
	remote := found.identity
	selected := found.selected
	// Equal/current means the exact signed installed release, not merely a
	// matching native numeric version. Stable advances base and sequence;
	// preview may keep its base, but must advance sequence and source.
	status := SignedCandidate
	if sameInstalledBuild(remote, installed) {
		status = Current
		selected = nil
	} else if !strictlyNewer(installed, remote) {
		return fail
	}
	// A later manual check cannot regress an earlier verified observation
	// in this app process, even after a verification failure or window close.
	if prior != nil && remote != prior.Release && !strictlyNewer(prior.Release, remote) {
		return fail
	}
	return Result{Status: status, Version: remote.BuildVersion, asset: selected, observation: &verifiedObservation{installed.PayloadSHA256, digestBytes(key), l.Target, remote}}
}

func identityFrom(p map[string]any, payloadSHA string) releaseIdentity {
	v, _ := version(str(p, "version"))
	seq, _ := integer(str(p, "release_sequence"), maxID, false)
	attempt, _ := number(p["source_ci_run_attempt"], 1000)
	return releaseIdentity{v, seq, str(p, "channel"), str(p, "build_version"), str(p, "tag"), str(p, "source_commit"), str(p, "source_tree"), str(p, "source_ci_run_id"), str(p, "build_run_id"), attempt, payloadSHA}
}

// Compare every signed build field common to the prepackage identity and
// final release manifest. Their payload hashes intentionally differ.
func sameInstalledBuild(a, b releaseIdentity) bool {
	a.PayloadSHA256 = ""
	b.PayloadSHA256 = ""
	return a == b
}

func compareVersion(a, b [3]int64) int {
	for i := range a {
		if a[i] > b[i] {
			return 1
		}
		if a[i] < b[i] {
			return -1
		}
	}
	return 0
}
func strictlyNewer(old, new releaseIdentity) bool {
	if old.Channel != new.Channel || new.Sequence <= old.Sequence || new.SourceCommit == old.SourceCommit {
		return false
	}
	c := compareVersion(new.Version, old.Version)
	return c > 0 || (c == 0 && old.Channel == "preview")
}

func installedIdentity(l LocalBuild, key ed25519.PublicKey) (releaseIdentity, bool) {
	var zero releaseIdentity
	if !supported(l) || !validPublicKey(key) {
		return zero, false
	}
	p, hash, ok := verifySignedPayload(l.SignedInstalledIdentity, key, installedDomain)
	if !ok || !exact(p, "schema_version", "repository", "repository_id", "product_name", "app_id", "target", "channel", "version", "build_version", "tag", "release_sequence", "source_commit", "source_tree", "source_ci_run_id", "source_ci_run_attempt", "build_run_id") || !buildFields(p) || str(p, "version") != l.Version || str(p, "target") != l.Target {
		return zero, false
	}
	channel := "stable"
	if l.PreviewOptIn {
		channel = "preview"
	}
	if str(p, "channel") != channel {
		return zero, false
	}
	return identityFrom(p, hash), true
}

func digestBytes(b []byte) string           { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func exactFalse(v any) bool                 { b, ok := v.(bool); return ok && !b }
func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }
func validHex(s string, n int) bool {
	if len(s) != n || strings.Trim(s, "0") == "" {
		return false
	}
	for i := range s {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func integer(s string, max int64, zero bool) (int64, bool) {
	if s == "" || len(s) > 16 || len(s) > 1 && s[0] == '0' {
		return 0, false
	}
	for i := range s {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, e := strconv.ParseInt(s, 10, 64)
	return n, e == nil && n <= max && (zero || n > 0)
}
func id(s string) bool { _, ok := integer(s, maxID, false); return ok }
func idNumber(v any) string {
	n, ok := v.(json.Number)
	if !ok || !id(string(n)) {
		return ""
	}
	return string(n)
}
func number(v any, max int64) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	return integer(string(n), max, false)
}
func version(s string) ([3]int64, bool) {
	var v [3]int64
	p := strings.Split(s, ".")
	if len(p) != 3 {
		return v, false
	}
	for i, x := range p {
		n, ok := integer(x, 65535, true)
		if !ok {
			return v, false
		}
		v[i] = n
	}
	return v, v != [3]int64{}
}
func platform(t string) (ext, signing string, ok bool) {
	switch t {
	case "macos-arm64", "macos-x86_64":
		return ".dmg", "apple-developer-id-notarized", true
	case "windows-x64", "windows-arm64":
		return ".exe", "windows-authenticode", true
	}
	return "", "", false
}
func exact(m map[string]any, keys ...string) bool {
	if len(m) != len(keys) {
		return false
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}
func canonical64(s string) ([]byte, bool) {
	b, e := base64.StdEncoding.Strict().DecodeString(s)
	return b, e == nil && base64.StdEncoding.EncodeToString(b) == s
}
func verifySignedPayload(raw []byte, key ed25519.PublicKey, signingDomain string) (map[string]any, string, bool) {
	if !validPublicKey(key) {
		return nil, "", false
	}
	env, ok := decodeObject(raw, maxManifest)
	if !ok || !exact(env, "schema_version", "key_id", "payload", "signature") || idNumber(env["schema_version"]) != "1" || str(env, "key_id") != digestBytes(key) {
		return nil, "", false
	}
	payload, ok := canonical64(str(env, "payload"))
	if !ok || len(payload) > maxManifest {
		return nil, "", false
	}
	sig, ok := canonical64(str(env, "signature"))
	if !ok || len(sig) != ed25519.SignatureSize || !ed25519.Verify(key, append([]byte(signingDomain), payload...), sig) {
		return nil, "", false
	}
	p, ok := decodeObject(payload, maxManifest)
	if !ok {
		return nil, "", false
	}
	return p, digestBytes(payload), true
}
func buildFields(p map[string]any) bool {
	if idNumber(p["schema_version"]) != "1" || str(p, "repository") != repository || str(p, "repository_id") != repositoryID || str(p, "product_name") != productName || str(p, "app_id") != appID {
		return false
	}
	v := str(p, "version")
	if _, ok := version(v); !ok || !validHex(str(p, "source_commit"), 40) || !validHex(str(p, "source_tree"), 40) {
		return false
	}
	build := v
	switch str(p, "channel") {
	case "stable":
	case "preview":
		build += "-preview.g" + str(p, "source_commit")
	default:
		return false
	}
	if str(p, "build_version") != build || str(p, "tag") != "v"+build {
		return false
	}
	for _, k := range []string{"release_sequence", "source_ci_run_id", "build_run_id"} {
		if !id(str(p, k)) {
			return false
		}
	}
	_, ok := number(p["source_ci_run_attempt"], 1000)
	return ok
}

func verifyEnvelope(raw []byte, key ed25519.PublicKey) (map[string]any, string, bool) {
	p, hash, ok := verifySignedPayload(raw, key, domain)
	if !ok || !exact(p, "schema_version", "repository", "repository_id", "product_name", "app_id", "channel", "version", "build_version", "tag", "release_sequence", "source_commit", "source_tree", "source_ci_run_id", "source_ci_run_attempt", "build_run_id", "release_id", "assets") || !buildFields(p) || !id(str(p, "release_id")) {
		return nil, "", false
	}
	return p, hash, true
}

func signedAssets(v any, tag string) ([]asset, bool) {
	rows, ok := v.([]any)
	if !ok || len(rows) < 2 || len(rows) > 4 {
		return nil, false
	}
	seen := map[string]bool{}
	ids := map[string]bool{}
	out := make([]asset, 0, len(rows))
	for _, x := range rows {
		m, ok := x.(map[string]any)
		if !ok || !exact(m, "target", "role", "filename", "size_bytes", "sha256", "asset_id", "release_url", "platform_signing", "evidence") {
			return nil, false
		}
		t := str(m, "target")
		ext, signing, ok := platform(t)
		if !ok || seen[t] || str(m, "role") != "native-installer" || str(m, "platform_signing") != signing {
			return nil, false
		}
		name := "Tori-" + strings.TrimPrefix(tag, "v") + "-" + t + ext
		aid := str(m, "asset_id")
		hash := str(m, "sha256")
		size, ok := number(m["size_bytes"], maxArtifact)
		if !ok || !id(aid) || ids[aid] || !validHex(hash, 64) || str(m, "filename") != name || str(m, "release_url") != download+tag+"/"+name {
			return nil, false
		}
		ev, ok := m["evidence"].(map[string]any)
		if !ok || !exact(ev, "build_sha256", "runtime_smoke_sha256", "install_smoke_sha256", "platform_signature_sha256", "sbom_sha256") {
			return nil, false
		}
		for k := range ev {
			if !validHex(str(ev, k), 64) {
				return nil, false
			}
		}
		seen[t] = true
		ids[aid] = true
		out = append(out, asset{name, aid, hash, t, str(m, "release_url"), size})
	}
	return out, seen["macos-arm64"] && seen["windows-x64"]
}
func releaseAssets(v any, tag string) (map[string]asset, bool) {
	rows, ok := v.([]any)
	if !ok || len(rows) < 3 || len(rows) > 5 {
		return nil, false
	}
	out := map[string]asset{}
	ids := map[string]bool{}
	for _, x := range rows {
		m, ok := x.(map[string]any)
		if !ok {
			return nil, false
		}
		name := str(m, "name")
		aid := idNumber(m["id"])
		hash := strings.TrimPrefix(str(m, "digest"), "sha256:")
		size, ok := number(m["size"], maxArtifact)
		validName := name == manifestName
		for _, t := range []string{"macos-arm64", "macos-x86_64", "windows-x64", "windows-arm64"} {
			ext, _, _ := platform(t)
			validName = validName || name == "Tori-"+strings.TrimPrefix(tag, "v")+"-"+t+ext
		}
		if _, exists := out[name]; exists || !ok || !validName || aid == "" || ids[aid] || str(m, "state") != "uploaded" || !validHex(hash, 64) || str(m, "digest") != "sha256:"+hash || str(m, "browser_download_url") != download+tag+"/"+name || str(m, "url") != api+"/releases/assets/"+aid {
			return nil, false
		}
		ids[aid] = true
		out[name] = asset{name, aid, hash, "", str(m, "browser_download_url"), size}
	}
	return out, true
}
func decodeJSON(b []byte, max int) (any, bool) {
	if len(b) == 0 || len(b) > max || !utf8.Valid(b) {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	budget := 20000
	v, e := decodeValue(d, 0, &budget)
	if e != nil {
		return nil, false
	}
	if _, e = d.Token(); e != io.EOF {
		return nil, false
	}
	return v, true
}
func decodeObject(b []byte, max int) (map[string]any, bool) {
	v, ok := decodeJSON(b, max)
	if !ok {
		return nil, false
	}
	m, ok := v.(map[string]any)
	return m, ok
}

func decodeValue(d *json.Decoder, depth int, budget *int) (any, error) {
	*budget--
	if *budget < 0 || depth > 20 {
		return nil, errors.New("JSON limits")
	}
	t, e := d.Token()
	if e != nil {
		return nil, e
	}
	switch t {
	case json.Delim('{'):
		m := map[string]any{}
		for d.More() {
			k, e := d.Token()
			s, ok := k.(string)
			if e != nil || !ok {
				return nil, errors.New("JSON key")
			}
			if _, exists := m[s]; exists {
				return nil, errors.New("duplicate JSON key")
			}
			v, e := decodeValue(d, depth+1, budget)
			if e != nil {
				return nil, e
			}
			m[s] = v
		}
		end, e := d.Token()
		if e != nil || end != json.Delim('}') {
			return nil, errors.New("JSON object")
		}
		return m, nil
	case json.Delim('['):
		a := []any{}
		for d.More() {
			v, e := decodeValue(d, depth+1, budget)
			if e != nil {
				return nil, e
			}
			a = append(a, v)
		}
		end, e := d.Token()
		if e != nil || end != json.Delim(']') {
			return nil, errors.New("JSON array")
		}
		return a, nil
	case json.Delim('}'), json.Delim(']'):
		return nil, errors.New("JSON delimiter")
	default:
		return t, nil
	}
}
func getJSON(ctx context.Context, c *http.Client, u string) (map[string]any, bool) {
	b, ok := getBytes(ctx, c, u, maxAPI, false)
	if !ok {
		return nil, false
	}
	return decodeObject(b, maxAPI)
}

// One explicit CDN redirect only, from the exact versioned manifest URL.
// No credentials/referrer/cookies or automatic redirects; unknown layouts fail closed.
var cdnPath = regexp.MustCompile("^/github-production-release-asset-[0-9a-f]{6,16}/1518362903/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func validCDN(raw string) bool {
	if len(raw) > 8192 {
		return false
	}
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Host == "release-assets.githubusercontent.com" && u.User == nil && u.Opaque == "" && u.RawPath == "" && u.Fragment == "" && !u.ForceQuery && u.RawQuery != "" && cdnPath.MatchString(u.Path)
}
func getBytes(ctx context.Context, c *http.Client, u string, max int64, allowCDN bool) ([]byte, bool) {
	for i := 0; i < 2; i++ {
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if e != nil {
			return nil, false
		}
		req.Header.Set("Accept", "application/json, application/octet-stream")
		req.Header.Set("User-Agent", "Tori-Release-Check/1")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		response, e := c.Do(req)
		if e != nil {
			return nil, false
		}
		if response.StatusCode == http.StatusFound || response.StatusCode == http.StatusTemporaryRedirect || response.StatusCode == http.StatusSeeOther {
			locations := response.Header.Values("Location")
			response.Body.Close()
			if i != 0 || !allowCDN || len(locations) != 1 || !validCDN(locations[0]) {
				return nil, false
			}
			u = locations[0]
			continue
		}
		if response.StatusCode != http.StatusOK || response.ContentLength > max || response.Header.Get("Content-Encoding") != "" {
			response.Body.Close()
			return nil, false
		}
		b, e := io.ReadAll(io.LimitReader(response.Body, max+1))
		response.Body.Close()
		return b, e == nil && int64(len(b)) <= max
	}
	return nil, false
}

func verifyOfficialSource(ctx context.Context, client *http.Client, p map[string]any, tag string) bool {
	// Verify the repository-owned tag resolves to the exact signed commit.
	ref, ok := getJSON(ctx, client, api+"/git/ref/tags/"+tag)
	if !ok || str(ref, "ref") != "refs/tags/"+tag || str(ref, "url") != api+"/git/refs/tags/"+tag {
		return false
	}
	obj, ok := ref["object"].(map[string]any)
	if !ok || str(obj, "type") != "commit" || str(obj, "sha") != str(p, "source_commit") || str(obj, "url") != api+"/git/commits/"+str(p, "source_commit") {
		return false
	}
	// This initial checker accepts lightweight tags only. An annotated tag
	// requires exact tag-object verification and is not silently accepted.
	// Bind the claimed source tree to the same exact repository commit object.
	sha := str(p, "source_commit")
	commit, ok := getJSON(ctx, client, api+"/git/commits/"+sha)
	if !ok || str(commit, "sha") != sha || str(commit, "url") != api+"/git/commits/"+sha {
		return false
	}
	tree, ok := commit["tree"].(map[string]any)
	if !ok || str(tree, "sha") != str(p, "source_tree") || str(tree, "url") != api+"/git/trees/"+str(p, "source_tree") {
		return false
	}
	return true
}
