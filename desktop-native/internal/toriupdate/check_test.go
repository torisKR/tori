package toriupdate

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
)

var syntheticPrivate = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x37}, 32)) // known fixture only; never shipped/reused
var syntheticPublic = syntheticPrivate.Public().(ed25519.PublicKey)

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func enc(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
func fixturePayload(version string) map[string]any {
	hash := strings.Repeat("a", 64)
	evidence := map[string]any{"build_sha256": hash, "runtime_smoke_sha256": hash, "install_smoke_sha256": hash, "platform_signature_sha256": hash, "sbom_sha256": hash}
	asset := func(target, ext, id, signing string, bytes_ []byte) map[string]any {
		name := "Tori-" + version + "-" + target + "." + ext
		return map[string]any{"target": target, "role": "native-installer", "filename": name, "size_bytes": len(bytes_), "sha256": digest(bytes_), "asset_id": id, "release_url": "https://github.com/torisKR/tori/releases/download/v" + version + "/" + name, "platform_signing": signing, "evidence": evidence}
	}
	return map[string]any{"schema_version": 1, "repository": "torisKR/tori", "repository_id": "1518362903", "product_name": "Tori", "app_id": "com.toris.tori.native", "channel": "stable", "version": version, "build_version": version, "tag": "v" + version, "release_sequence": "42", "source_commit": strings.Repeat("b", 40), "source_tree": strings.Repeat("c", 40), "source_ci_run_id": "111", "source_ci_run_attempt": 1, "build_run_id": "222", "release_id": "333", "assets": []map[string]any{asset("macos-arm64", "dmg", "444", "apple-developer-id-notarized", []byte("fixture DMG only")), asset("windows-x64", "exe", "555", "windows-authenticode", []byte("fixture EXE only"))}}
}
func signRaw(payload []byte) []byte { return signFixtureKey(payload, syntheticPrivate) }
func signFixtureKey(payload []byte, key ed25519.PrivateKey) []byte {
	return signDomainFixtureKey(payload, key, domain)
}
func signDomainFixtureKey(payload []byte, key ed25519.PrivateKey, signingDomain string) []byte {
	signed := append([]byte(signingDomain), payload...)
	pub := key.Public().(ed25519.PublicKey)
	return enc(map[string]any{"schema_version": 1, "key_id": digest(pub), "payload": base64.StdEncoding.EncodeToString(payload), "signature": base64.StdEncoding.EncodeToString(ed25519.Sign(key, signed))})
}
func signInstalledFixture(p map[string]any, target string, key ed25519.PrivateKey) []byte {
	installed := map[string]any{}
	for _, name := range []string{"schema_version", "repository", "repository_id", "product_name", "app_id", "channel", "version", "build_version", "tag", "release_sequence", "source_commit", "source_tree", "source_ci_run_id", "source_ci_run_attempt", "build_run_id"} {
		installed[name] = p[name]
	}
	installed["target"] = target
	return signDomainFixtureKey(enc(installed), key, installedDomain)
}
func fixtureRelease(p map[string]any, envelope []byte) map[string]any {
	version := p["version"].(string)
	tag := "v" + version
	rows := []map[string]any{}
	for _, a := range p["assets"].([]map[string]any) {
		id := a["asset_id"].(string)
		number, _ := strconv.ParseInt(id, 10, 64)
		rows = append(rows, map[string]any{"id": number, "name": a["filename"], "state": "uploaded", "size": a["size_bytes"], "digest": "sha256:" + a["sha256"].(string), "browser_download_url": a["release_url"], "url": "https://api.github.com/repos/torisKR/tori/releases/assets/" + id})
	}
	rows = append(rows, map[string]any{"id": 666, "name": "tori-release-manifest.json", "state": "uploaded", "size": len(envelope), "digest": "sha256:" + digest(envelope), "browser_download_url": "https://github.com/torisKR/tori/releases/download/" + tag + "/tori-release-manifest.json", "url": "https://api.github.com/repos/torisKR/tori/releases/assets/666"})
	return map[string]any{"id": 333, "tag_name": tag, "draft": false, "prerelease": false, "url": "https://api.github.com/repos/torisKR/tori/releases/333", "assets": rows, "unknown_github_field": true}
}
func localStable() LocalBuild {
	return localStableVersion("0.1.0")
}
func localStableVersion(v string) LocalBuild {
	p := fixturePayload(v)
	p["source_commit"] = strings.Repeat("e", 40)
	p["source_tree"] = strings.Repeat("f", 40)
	p["release_sequence"] = "40"
	return LocalBuild{ProductName: "Tori", AppID: "com.toris.tori.native", Version: v, Target: "macos-arm64", NativeIdentityVerified: true, SignedInstalledIdentity: signInstalledFixture(p, "macos-arm64", syntheticPrivate)}
}

// Real HTTP socket on loopback with a test-only RoundTripper rewrite. The
// checker itself still constructs exact official URLs and decides redirects.
// No test can reach an actual external host.
type localTransport struct {
	u        *url.URL
	tr       *http.Transport
	mu       sync.Mutex
	requests []string
}

func (l *localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	l.mu.Lock()
	l.requests = append(l.requests, r.URL.String())
	l.mu.Unlock()
	if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Proxy-Authorization") != "" {
		return nil, errors.New("unexpected credential")
	}
	if r.URL.Host != "api.github.com" && r.URL.Host != "github.com" && r.URL.Host != "release-assets.githubusercontent.com" {
		return nil, errors.New("test refused external host")
	}
	req := r.Clone(r.Context())
	u := *r.URL
	u.Scheme, u.Host = l.u.Scheme, l.u.Host
	req.URL = &u
	req.Host = r.URL.Host
	resp, err := l.tr.RoundTrip(req)
	if resp != nil {
		resp.Request = r
	}
	return resp, err
}
func (l *localTransport) count() int { l.mu.Lock(); defer l.mu.Unlock(); return len(l.requests) }

type fixtureOpts struct {
	manifest                         []byte
	release                          map[string]any
	redirect                         string
	apiRedirect                      bool
	missing                          bool
	oversized                        bool
	repoWrong, tagWrong, cdnRedirect bool
	treeWrong, commitWrong           bool
	commit                           string
}

func fixtureTransport(t *testing.T, o fixtureOpts) *localTransport {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "api.github.com" && r.URL.Path == "/repos/torisKR/tori" {
			if o.repoWrong {
				w.Write(enc(map[string]any{"id": 999, "full_name": "torisKR/tori", "url": api}))
				return
			}
			w.Write(enc(map[string]any{"id": 1518362903, "full_name": "torisKR/tori", "url": api}))
			return
		}
		if r.Host == "api.github.com" && strings.HasPrefix(r.URL.Path, "/repos/torisKR/tori/git/ref/tags/") {
			tag := o.release["tag_name"].(string)
			sha := strings.Repeat("b", 40)
			if o.commit != "" {
				sha = o.commit
			}
			if o.tagWrong {
				sha = strings.Repeat("d", 40)
			}
			w.Write(enc(map[string]any{"ref": "refs/tags/" + tag, "url": api + "/git/refs/tags/" + tag, "object": map[string]any{"type": "commit", "sha": sha, "url": api + "/git/commits/" + sha}}))
			return
		}
		if r.Host == "api.github.com" && strings.HasPrefix(r.URL.Path, "/repos/torisKR/tori/git/commits/") {
			sha := strings.TrimPrefix(r.URL.Path, "/repos/torisKR/tori/git/commits/")
			// Read only synthetic fixture manifest payload for the exact tree.
			var outer map[string]any
			_ = json.Unmarshal(o.manifest, &outer)
			signed, _ := base64.StdEncoding.DecodeString(str(outer, "payload"))
			var payload map[string]any
			_ = json.Unmarshal(signed, &payload)
			tree := str(payload, "source_tree")
			if o.treeWrong {
				tree = strings.Repeat("9", 40)
			}
			if o.commitWrong {
				sha = strings.Repeat("8", 40)
			}
			w.Write(enc(map[string]any{"sha": sha, "url": api + "/git/commits/" + sha, "tree": map[string]any{"sha": tree, "url": api + "/git/trees/" + tree}}))
			return
		}
		if r.Host == "api.github.com" && r.URL.Path == "/repos/torisKR/tori/releases/latest" {
			if o.apiRedirect {
				http.Redirect(w, r, "https://foreign.invalid/", http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write(enc(o.release))
			return
		}
		if r.Host == "github.com" && strings.HasSuffix(r.URL.Path, "/tori-release-manifest.json") {
			if o.missing {
				http.NotFound(w, r)
				return
			}
			if o.redirect != "" {
				http.Redirect(w, r, o.redirect, http.StatusFound)
				return
			}
			w.Write(o.manifest)
			return
		}
		if r.Host == "release-assets.githubusercontent.com" {
			if o.cdnRedirect {
				http.Redirect(w, r, "https://foreign.invalid/", http.StatusFound)
				return
			}
			if o.oversized {
				w.Write(bytes.Repeat([]byte{'x'}, 256*1024))
				return
			}
			w.Write(o.manifest)
			return
		}
		http.NotFound(w, r)
	}))
	u, _ := url.Parse(srv.URL)
	tr := &http.Transport{Proxy: nil, DisableKeepAlives: true}
	t.Cleanup(func() { tr.CloseIdleConnections(); srv.Close() })
	return &localTransport{u: u, tr: tr}
}
func TestToriUpdateSignedCandidateAndByteVerification(t *testing.T) {
	p := fixturePayload("0.2.0")
	env := signRaw(enc(p))
	rel := fixtureRelease(p, env)
	tr := fixtureTransport(t, fixtureOpts{manifest: env, release: rel, redirect: "https://release-assets.githubusercontent.com/github-production-release-asset-2e65be/1518362903/12345678-abcd-4321-a123-123456789abc?sig=fixture"})
	got := check(context.Background(), localStable(), syntheticPublic, tr)
	if got.Status != SignedCandidate || got.Version != "0.2.0" || tr.count() != 6 {
		t.Fatalf("expected verified metadata only, got %+v requests=%d", got, tr.count())
	}
	if got.InstallReady() {
		t.Fatal("metadata cannot authorize installation")
	}
	if err := got.VerifyArtifact(bytes.NewReader([]byte("fixture DMG only"))); err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{[]byte("fixture DMG onlx"), []byte("fixture"), []byte("fixture DMG onlyx")} {
		if got.VerifyArtifact(bytes.NewReader(b)) == nil {
			t.Fatal("unverified artifact bytes accepted")
		}
	}
}
func TestToriUpdateFailClosedLocalAndPreview(t *testing.T) {
	p := fixturePayload("0.2.0")
	env := signRaw(enc(p))
	tr := fixtureTransport(t, fixtureOpts{manifest: env, release: fixtureRelease(p, env)})
	for _, f := range []func() (LocalBuild, ed25519.PublicKey){
		func() (LocalBuild, ed25519.PublicKey) { return localStable(), nil },
		func() (LocalBuild, ed25519.PublicKey) {
			l := localStable()
			l.PreviewOptIn = true
			return l, syntheticPublic
		},
		func() (LocalBuild, ed25519.PublicKey) {
			l := localStable()
			l.Version = "0.1.0-dev"
			return l, syntheticPublic
		},
		func() (LocalBuild, ed25519.PublicKey) {
			l := localStable()
			l.NativeIdentityVerified = false
			return l, syntheticPublic
		},
		func() (LocalBuild, ed25519.PublicKey) {
			l := localStable()
			l.AppID = "me.yetone.alma"
			return l, syntheticPublic
		},
		func() (LocalBuild, ed25519.PublicKey) {
			l := localStable()
			l.Target = "linux-x64"
			return l, syntheticPublic
		},
	} {
		l, key := f()
		r := check(context.Background(), l, key, tr)
		if r.Status == SignedCandidate || r.Status == Current || tr.count() != 0 {
			t.Fatalf("unsafe local state reached HTTP: %+v", r)
		}
	}
	// Even a well-shaped stable profile cannot use a production trust key
	// until a reviewed source change supplies one.
	if r := CheckOfficial(context.Background(), localStable()); r.Status != TrustUnavailable {
		t.Fatalf("unexpected production trust %+v", r)
	}
}
func TestToriUpdateRejectManifestAndReleaseMismatch(t *testing.T) {
	for name, change := range map[string]func(p map[string]any){
		"foreign repo":  func(p map[string]any) { p["repository"] = "yetone/alma" },
		"foreign ID":    func(p map[string]any) { p["app_id"] = "me.yetone.alma" },
		"wrong repo id": func(p map[string]any) { p["repository_id"] = "123" },
		"bad tag":       func(p map[string]any) { p["tag"] = "v0.2.1" },
		"preview":       func(p map[string]any) { p["channel"] = "preview" },
		"foreign asset": func(p map[string]any) {
			p["assets"].([]map[string]any)[0]["release_url"] = "https://foreign.invalid/file.dmg"
		},
		"missing target": func(p map[string]any) { p["assets"] = p["assets"].([]map[string]any)[1:] },
		"bad evidence": func(p map[string]any) {
			p["assets"].([]map[string]any)[0]["evidence"].(map[string]any)["platform_signature_sha256"] = ""
		},
		"unknown payload": func(p map[string]any) { p["extra"] = true },
	} {
		t.Run(name, func(t *testing.T) {
			p := fixturePayload("0.2.0")
			change(p)
			e := signRaw(enc(p))
			tr := fixtureTransport(t, fixtureOpts{manifest: e, release: fixtureRelease(p, e)})
			if r := check(context.Background(), localStable(), syntheticPublic, tr); r.Status == SignedCandidate || r.InstallReady() {
				t.Fatalf("unsafe result %+v", r)
			}
		})
	}
	for _, kind := range []string{"bad signature", "duplicate payload", "missing installer", "mismatched asset id", "digest missing", "draft", "wrong release id", "manifest missing", "foreign redirect", "api redirect", "wrong repo metadata", "wrong tag commit", "oversized manifest", "wrong CDN repo", "invalid CDN chain"} {
		t.Run(kind, func(t *testing.T) {
			p := fixturePayload("0.2.0")
			payload := enc(p)
			if kind == "duplicate payload" {
				payload = append([]byte("{\"schema_version\":1,"), payload[1:]...)
			}
			e := signRaw(payload)
			if kind == "bad signature" {
				var v map[string]any
				json.Unmarshal(e, &v)
				v["signature"] = base64.StdEncoding.EncodeToString(make([]byte, 64))
				e = enc(v)
			}
			r := fixtureRelease(p, e)
			o := fixtureOpts{manifest: e, release: r}
			switch kind {
			case "missing installer":
				r["assets"] = r["assets"].([]map[string]any)[1:]
			case "mismatched asset id":
				r["assets"].([]map[string]any)[0]["id"] = 777
			case "digest missing":
				r["assets"].([]map[string]any)[0]["digest"] = nil
			case "draft":
				r["draft"] = true
			case "wrong release id":
				r["id"] = 999
			case "manifest missing":
				o.missing = true
			case "foreign redirect":
				o.redirect = "https://foreign.invalid/github-production-release-asset-2e65be/a?sig=fixture"
			case "api redirect":
				o.apiRedirect = true
			case "wrong repo metadata":
				o.repoWrong = true
			case "wrong tag commit":
				o.tagWrong = true
			case "oversized manifest":
				o.redirect = "https://release-assets.githubusercontent.com/github-production-release-asset-2e65be/1518362903/12345678-abcd-4321-a123-123456789abc?sig=fixture"
				o.oversized = true
			case "wrong CDN repo":
				o.redirect = "https://release-assets.githubusercontent.com/github-production-release-asset-2e65be/999/12345678-abcd-4321-a123-123456789abc?sig=fixture"
			case "invalid CDN chain":
				o.redirect = "https://release-assets.githubusercontent.com/github-production-release-asset-2e65be/1518362903/12345678-abcd-4321-a123-123456789abc?sig=fixture"
				o.cdnRedirect = true
			}
			tr := fixtureTransport(t, o)
			got := check(context.Background(), localStable(), syntheticPublic, tr)
			if got.Status == SignedCandidate || got.Status == Current || got.InstallReady() {
				t.Fatalf("unsafe result %+v", got)
			}
		})
	}
}
func TestToriUpdateStableComparison(t *testing.T) {
	for _, v := range []string{"0.1.0", "0.0.9", "0.10.0"} {
		p := fixturePayload(v)
		env := signRaw(enc(p))
		tr := fixtureTransport(t, fixtureOpts{manifest: env, release: fixtureRelease(p, env)})
		local := localStable()
		if v == "0.1.0" {
			local.SignedInstalledIdentity = signInstalledFixture(p, local.Target, syntheticPrivate)
		}
		got := check(context.Background(), local, syntheticPublic, tr)
		want := SignedCandidate
		if v == "0.1.0" {
			want = Current
		}
		if v == "0.0.9" {
			want = VerificationFailed
		}
		if got.Status != want {
			t.Fatalf("%s: got %+v want %s", v, got, want)
		}
	}
}
func TestToriUpdateBoundedArtifactReader(t *testing.T) {
	var r Result
	if r.VerifyArtifact(io.Reader(strings.NewReader("x"))) == nil {
		t.Fatal("zero/unverified result let artifact through")
	}
	_ = fmt.Sprintf("%v", r)
}

// This vector was generated independently by the CD verifier using a publicly
// known synthetic fixture key. It is not a real signing key or release.
func TestToriUpdateCDVerifierVector(t *testing.T) {
	raw, e := os.ReadFile("testdata/cd-manifest.json")
	if e != nil {
		t.Fatal(e)
	}
	keyHex, e := os.ReadFile("testdata/cd-public-key.hex")
	if e != nil {
		t.Fatal(e)
	}
	key, e := hex.DecodeString(string(keyHex))
	if e != nil {
		t.Fatal(e)
	}
	// Bind the vector's independent release record to normal GitHub API fields.
	norm, e := os.ReadFile("testdata/cd-release.json")
	if e != nil {
		t.Fatal(e)
	}
	m, ok := decodeObject(norm, maxAPI)
	if !ok {
		t.Fatal("invalid CD release vector")
	}
	rid := str(m, "id")
	releaseID, _ := strconv.ParseInt(rid, 10, 64)
	rows := []map[string]any{}
	for _, x := range m["assets"].([]any) {
		a := x.(map[string]any)
		aid := str(a, "id")
		n, _ := strconv.ParseInt(aid, 10, 64)
		rows = append(rows, map[string]any{"id": n, "name": str(a, "name"), "state": str(a, "state"), "size": a["size_bytes"], "digest": "sha256:" + str(a, "sha256"), "browser_download_url": str(a, "download_url"), "url": api + "/releases/assets/" + aid})
	}
	tr := fixtureTransport(t, fixtureOpts{manifest: raw, commit: str(m, "peeled_commit"), release: map[string]any{"id": releaseID, "tag_name": str(m, "tag"), "draft": false, "prerelease": false, "url": api + "/releases/" + rid, "assets": rows}})
	// Exact independent CD pre-package installed identity vector, generated
	// by the separate verifier under the same public deterministic fixture key.
	// It uses its own signing domain; no final installer hash is embedded.
	localRaw, e := os.ReadFile("testdata/cd-installed-identity.json")
	if e != nil {
		t.Fatal(e)
	}
	l := localStableVersion("1.2.2")
	l.SignedInstalledIdentity = localRaw
	r := check(context.Background(), l, ed25519.PublicKey(key), tr)
	if r.Status != SignedCandidate || r.Version != "1.2.3" || r.InstallReady() {
		t.Fatalf("independent CD vector rejected: %+v", r)
	}
}
