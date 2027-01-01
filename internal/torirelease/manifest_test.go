package torirelease

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func h(s string) string { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }
func fixture() Payload {
	p := Payload{SchemaVersion: 1, Repository: Repository, RepositoryID: RepositoryID, ProductName: "Tori", AppID: "com.toris.tori.native", Channel: "stable", Version: "1.2.3", BuildVersion: "1.2.3", Tag: "v1.2.3", ReleaseSequence: "90", SourceCommit: strings.Repeat("a", 40), SourceTree: strings.Repeat("b", 40), SourceCIRunID: "53159261803", SourceCIRunAttempt: 1, BuildRunID: "53159261804", ReleaseID: "100"}
	p.Assets = []Asset{
		{Target: "macos-arm64", Role: "native-installer", Filename: "Tori-1.2.3-macos-arm64.dmg", SizeBytes: 1000, SHA256: h("mac fixture"), AssetID: "201", ReleaseURL: "https://github.com/torisKR/tori/releases/download/v1.2.3/Tori-1.2.3-macos-arm64.dmg", PlatformSigning: "apple-developer-id-notarized", Evidence: Evidence{h("a"), h("b"), h("c"), h("d"), h("e")}},
		{Target: "windows-x64", Role: "native-installer", Filename: "Tori-1.2.3-windows-x64.exe", SizeBytes: 2000, SHA256: h("win fixture"), AssetID: "202", ReleaseURL: "https://github.com/torisKR/tori/releases/download/v1.2.3/Tori-1.2.3-windows-x64.exe", PlatformSigning: "windows-authenticode", Evidence: Evidence{h("f"), h("g"), h("h"), h("i"), h("j")}},
	}
	return p
}

// Test-only deterministic keys: no real release signer key or service.
func key(seed byte) (ed25519.PublicKey, ed25519.PrivateKey) {
	s := make([]byte, ed25519.SeedSize)
	for i := range s {
		s[i] = seed
	}
	k := ed25519.NewKeyFromSeed(s)
	return k.Public().(ed25519.PublicKey), k
}
func envelope(t *testing.T, payload []byte, seed byte) ([]byte, ed25519.PublicKey) {
	t.Helper()
	pub, priv := key(seed)
	sig := ed25519.Sign(priv, append([]byte(SignatureDomain), payload...))
	kid := sha256.Sum256(pub)
	raw, err := json.Marshal(Envelope{SchemaVersion: 1, KeyID: hex.EncodeToString(kid[:]), Payload: base64.StdEncoding.EncodeToString(payload), Signature: base64.StdEncoding.EncodeToString(sig)})
	if err != nil {
		t.Fatal(err)
	}
	return raw, pub
}
func signed(t *testing.T, p Payload) ([]byte, ed25519.PublicKey) {
	t.Helper()
	b, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	return envelope(t, b, 1)
}
func mustReject(t *testing.T, p Payload) {
	t.Helper()
	raw, pub := signed(t, p)
	if _, e := VerifyEnvelope(raw, pub); e == nil {
		t.Fatalf("unexpected accepts %+v", p)
	}
}
func TestAuthenticEnvelope(t *testing.T) {
	p := fixture()
	raw, pub := signed(t, p)
	v, e := VerifyEnvelope(raw, pub)
	if e != nil || v.SourceCommit != p.SourceCommit {
		t.Fatalf("%v %+v", e, v)
	}
}
func TestForgedSignature(t *testing.T) {
	raw, pub := signed(t, fixture())
	var e Envelope
	json.Unmarshal(raw, &e)
	e.Signature = base64.StdEncoding.EncodeToString(make([]byte, 64))
	raw, _ = json.Marshal(e)
	if _, err := VerifyEnvelope(raw, pub); err == nil {
		t.Fatal("accepted forged signature")
	}
}
func TestWrongTrustAnchor(t *testing.T) {
	raw, _ := signed(t, fixture())
	pub, _ := key(2)
	if _, err := VerifyEnvelope(raw, pub); err == nil {
		t.Fatal("accepted other key")
	}
}
func TestUnsignedAbsentKey(t *testing.T) {
	raw, _ := signed(t, fixture())
	if _, err := VerifyEnvelope(raw, nil); err == nil {
		t.Fatal("accepted without trust key")
	}
}
func TestDuplicateEnvelopeKey(t *testing.T) {
	raw, pub := signed(t, fixture())
	bad := append([]byte("{\"schema_version\":1,"), raw[1:]...)
	if _, e := VerifyEnvelope(bad, pub); e == nil {
		t.Fatal("duplicate key")
	}
}
func TestDuplicateSignedPayloadKey(t *testing.T) {
	p, _ := json.Marshal(fixture())
	raw, pub := envelope(t, append([]byte("{\"version\":\"9.9.9\","), p[1:]...), 1)
	if _, e := VerifyEnvelope(raw, pub); e == nil {
		t.Fatal("duplicate signed key")
	}
}
func TestWrongAssetURL(t *testing.T) {
	p := fixture()
	p.Assets[0].ReleaseURL = "https://example.com/Tori.dmg"
	mustReject(t, p)
}
func TestMovingLatestURL(t *testing.T) {
	p := fixture()
	p.Assets[0].ReleaseURL = "https://github.com/torisKR/tori/releases/latest/download/" + p.Assets[0].Filename
	mustReject(t, p)
}
func TestMissingTarget(t *testing.T) { p := fixture(); p.Assets = p.Assets[:1]; mustReject(t, p) }
func TestDuplicateAssetID(t *testing.T) {
	p := fixture()
	p.Assets[1].AssetID = p.Assets[0].AssetID
	mustReject(t, p)
}
func TestWrongSigningKind(t *testing.T) {
	p := fixture()
	p.Assets[0].PlatformSigning = "unsigned"
	mustReject(t, p)
}
func TestMissingEvidence(t *testing.T) {
	p := fixture()
	p.Assets[0].Evidence.InstallSmokeSHA256 = ""
	mustReject(t, p)
}
func TestZeroEvidence(t *testing.T) {
	p := fixture()
	p.Assets[0].Evidence.InstallSmokeSHA256 = strings.Repeat("0", 64)
	mustReject(t, p)
}
func TestOversizedAsset(t *testing.T) {
	p := fixture()
	p.Assets[0].SizeBytes = MaxArtifactBytes + 1
	mustReject(t, p)
}
func TestPathTraversal(t *testing.T) {
	p := fixture()
	p.Assets[0].Filename = "../" + p.Assets[0].Filename
	mustReject(t, p)
}
func TestWrongSource(t *testing.T) {
	p := fixture()
	p.SourceCommit = strings.Repeat("0", 40)
	mustReject(t, p)
}
func TestWrongStableTag(t *testing.T) { p := fixture(); p.Tag = "v1.2.2"; mustReject(t, p) }
func TestPreviewFullCommit(t *testing.T) {
	p := fixture()
	p.Channel = "preview"
	p.BuildVersion = p.Version + "-preview.g" + p.SourceCommit
	p.Tag = "v" + p.BuildVersion
	for i := range p.Assets {
		p.Assets[i].Filename = ExpectedFilename(p.BuildVersion, p.Assets[i].Target)
		p.Assets[i].ReleaseURL = AssetURL(p.Tag, p.Assets[i].Filename)
	}
	raw, pub := signed(t, p)
	if _, err := VerifyEnvelope(raw, pub); err != nil {
		t.Fatal(err)
	}
}
func TestPreviewShortTagRejected(t *testing.T) {
	p := fixture()
	p.Channel = "preview"
	p.BuildVersion = p.Version + "-preview.g" + p.SourceCommit[:12]
	p.Tag = "v" + p.BuildVersion
	mustReject(t, p)
}
func TestStableDowngrade(t *testing.T) {
	p := fixture()
	if _, e := CheckUpdate(&p, Installed{Channel: "stable", Version: "2.0.0", ReleaseSequence: "89", SourceCommit: strings.Repeat("c", 40)}, "macos-arm64"); e == nil {
		t.Fatal("downgrade")
	}
}
func TestStableEqualVersion(t *testing.T) {
	p := fixture()
	if _, e := CheckUpdate(&p, Installed{Channel: "stable", Version: p.Version, ReleaseSequence: "89", SourceCommit: strings.Repeat("c", 40)}, "macos-arm64"); e == nil {
		t.Fatal("equal version")
	}
}
func TestStableUpdate(t *testing.T) {
	p := fixture()
	a, e := CheckUpdate(&p, Installed{Channel: "stable", Version: "1.2.2", ReleaseSequence: "89", SourceCommit: strings.Repeat("c", 40)}, "macos-arm64")
	if e != nil || a.Target != "macos-arm64" {
		t.Fatal(e)
	}
}
func TestStaleSequence(t *testing.T) {
	p := fixture()
	if _, e := CheckUpdate(&p, Installed{Channel: "stable", Version: "1.2.2", ReleaseSequence: "91", SourceCommit: strings.Repeat("c", 40)}, "macos-arm64"); e == nil {
		t.Fatal("stale sequence")
	}
}
func TestCrossChannelUpdate(t *testing.T) {
	p := fixture()
	if _, e := CheckUpdate(&p, Installed{Channel: "preview", Version: "1.2.2", ReleaseSequence: "89", SourceCommit: strings.Repeat("c", 40)}, "macos-arm64"); e == nil {
		t.Fatal("implicit channel transition")
	}
}
func TestExternalRedirectDenied(t *testing.T) {
	p := fixture()
	if err := CheckReleaseRedirect(p.Assets[0].ReleaseURL, p.Assets[0].ReleaseURL, "https://evil.test/asset"); err == nil {
		t.Fatal("external redirect")
	}
}
func TestWrongRepoCDNRedirectDenied(t *testing.T) {
	p := fixture()
	if err := CheckReleaseRedirect(p.Assets[0].ReleaseURL, p.Assets[0].ReleaseURL, "https://release-assets.githubusercontent.com/github-production-release-asset/123/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"); err == nil {
		t.Fatal("wrong repo CDN redirect")
	}
}
func releaseFixture(raw []byte, p Payload) Release {
	r := Release{Repository: Repository, RepositoryID: RepositoryID, ID: p.ReleaseID, Tag: p.Tag, PeeledCommit: p.SourceCommit}
	for _, a := range p.Assets {
		r.Assets = append(r.Assets, ReleaseAsset{a.AssetID, a.Filename, a.SizeBytes, a.SHA256, "uploaded", a.ReleaseURL})
	}
	r.Assets = append(r.Assets, ReleaseAsset{"203", ManifestFilename, int64(len(raw)), sha(raw), "uploaded", AssetURL(p.Tag, ManifestFilename)})
	return r
}
func intentFixture(p Payload) Intent {
	return Intent{MainCommit: p.SourceCommit, MainTree: p.SourceTree, PeeledTagCommit: p.SourceCommit, SourceVersion: p.Version, Channel: p.Channel, Tag: p.Tag, ReleaseID: p.ReleaseID, SourceCIRunID: p.SourceCIRunID, BuildRunID: p.BuildRunID, ReleaseSequence: p.ReleaseSequence, SourceCIRunAttempt: p.SourceCIRunAttempt}
}
func TestSignedReleaseWithIndependentIntent(t *testing.T) {
	p := fixture()
	raw, pub := signed(t, p)
	if _, e := VerifyRelease(raw, pub, releaseFixture(raw, p), intentFixture(p), false); e != nil {
		t.Fatal(e)
	}
}
func TestReleaseFailures(t *testing.T) {
	p := fixture()
	raw, pub := signed(t, p)
	for n, mut := range map[string]func(*Release){
		"wrong repo": func(r *Release) { r.Repository = "some/tori" }, "wrong repo id": func(r *Release) { r.RepositoryID = "99" }, "wrong release id": func(r *Release) { r.ID = "99" }, "wrong peeled": func(r *Release) { r.PeeledCommit = strings.Repeat("f", 40) }, "wrong draft": func(r *Release) { r.Draft = true }, "wrong prerelease": func(r *Release) { r.Prerelease = true }, "missing manifest": func(r *Release) { r.Assets = r.Assets[:2] }, "manifest digest": func(r *Release) { r.Assets[2].SHA256 = h("tampered") }, "missing digest": func(r *Release) { r.Assets[0].SHA256 = "" }, "extra asset": func(r *Release) { r.Assets = append(r.Assets, ReleaseAsset{}) }, "wrong id": func(r *Release) { r.Assets[0].ID = "299" }, "duplicate id": func(r *Release) { r.Assets[0].ID = r.Assets[2].ID }, "wrong size": func(r *Release) { r.Assets[1].SizeBytes++ }, "wrong url": func(r *Release) { r.Assets[1].DownloadURL = "https://other.test/installer" }, "wrong state": func(r *Release) { r.Assets[1].State = "new" }, "wrong name": func(r *Release) { r.Assets[1].Name = "installer.exe" },
	} {
		t.Run(n, func(t *testing.T) {
			r := releaseFixture(raw, p)
			mut(&r)
			if _, e := VerifyRelease(raw, pub, r, intentFixture(p), false); e == nil {
				t.Fatal("accepted mismatched metadata")
			}
		})
	}
}
func TestIntentFailures(t *testing.T) {
	p := fixture()
	raw, pub := signed(t, p)
	for n, mut := range map[string]func(*Intent){"wrong source": func(i *Intent) { i.MainCommit = strings.Repeat("f", 40) }, "wrong tree": func(i *Intent) { i.MainTree = strings.Repeat("f", 40) }, "wrong source version": func(i *Intent) { i.SourceVersion = p.Version + "-dev" }, "wrong run": func(i *Intent) { i.SourceCIRunID = "123" }, "wrong attempt": func(i *Intent) { i.SourceCIRunAttempt++ }, "wrong build run": func(i *Intent) { i.BuildRunID = "123" }, "wrong release sequence": func(i *Intent) { i.ReleaseSequence = "91" }, "wrong peeled": func(i *Intent) { i.PeeledTagCommit = strings.Repeat("f", 40) }} {
		t.Run(n, func(t *testing.T) {
			i := intentFixture(p)
			mut(&i)
			if _, e := VerifyRelease(raw, pub, releaseFixture(raw, p), i, false); e == nil {
				t.Fatal("accepted mismatched intent")
			}
		})
	}
}
func TestDraftReviewNotPublished(t *testing.T) {
	p := fixture()
	raw, pub := signed(t, p)
	r := releaseFixture(raw, p)
	r.Draft = true
	if _, e := VerifyRelease(raw, pub, r, intentFixture(p), true); e != nil {
		t.Fatal(e)
	}
	if _, e := VerifyRelease(raw, pub, r, intentFixture(p), false); e == nil {
		t.Fatal("draft accepted as published")
	}
}
func TestOneScopedRedirectOnly(t *testing.T) {
	p := fixture()
	from := p.Assets[0].ReleaseURL
	to := "https://release-assets.githubusercontent.com/github-production-release-asset/1518362903/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa?sig=fixture"
	if e := CheckReleaseRedirect(from, from, to); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{"https://release-assets.githubusercontent.com.evil.test/github-production-release-asset/1518362903/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "https://release-assets.githubusercontent.com:443/github-production-release-asset/1518362903/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "https://evil@release-assets.githubusercontent.com/github-production-release-asset/1518362903/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "http://release-assets.githubusercontent.com/github-production-release-asset/1518362903/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", to + "#fragment"} {
		if e := CheckReleaseRedirect(from, from, bad); e == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	if e := CheckReleaseRedirect(from, to, to); e == nil {
		t.Fatal("redirect chain")
	}
}
func TestWrongCaseAndUnknownFields(t *testing.T) {
	p, _ := json.Marshal(fixture())
	for _, bad := range [][]byte{[]byte(strings.Replace(string(p), `"version":`, `"Version":`, 1)), append([]byte(`{"unknown":true,`), p[1:]...), append(p, []byte(` {}`)...)} {
		raw, pub := envelope(t, bad, 1)
		if _, e := VerifyEnvelope(raw, pub); e == nil {
			t.Fatal("accepted loose JSON")
		}
	}
}
func TestBadCanonicalBase64(t *testing.T) {
	raw, pub := signed(t, fixture())
	var e Envelope
	_ = json.Unmarshal(raw, &e)
	e.Payload = "\n" + e.Payload
	raw, _ = json.Marshal(e)
	if _, e := VerifyEnvelope(raw, pub); e == nil {
		t.Fatal("accepted newline base64")
	}
}

func TestIndependentWeakIdentityAnchorRefused(t *testing.T) {
	p := fixture()
	payload, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	// The identity point is never a valid generated trust anchor. With A=I,
	// R=I and S=0 the group equation holds for arbitrary bytes without a signer.
	pub := make(ed25519.PublicKey, 32)
	pub[0] = 1
	sig := make([]byte, 64)
	sig[0] = 1
	raw, err := json.Marshal(Envelope{SchemaVersion: 1, KeyID: sha(pub), Payload: base64.StdEncoding.EncodeToString(payload), Signature: base64.StdEncoding.EncodeToString(sig)})
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.Verify(pub, append([]byte(SignatureDomain), payload...), sig) {
		t.Fatal("underlying identity fixture did not reproduce")
	}
	if _, err = VerifyEnvelope(raw, pub); err == nil {
		t.Fatal("weak identity anchor authenticates without a signer")
	}
}

func TestIndependentStrictTrustAnchorCoordinates(t *testing.T) {
	for _, value := range []string{
		"0000000000000000000000000000000000000000000000000000000000000000",
		"0100000000000000000000000000000000000000000000000000000000000000",
		"ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
		"26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
		"c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a",
		"edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
		"eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
		"ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
	} {
		for _, sign := range []byte{0, 128} {
			p, err := hex.DecodeString(value)
			if err != nil {
				t.Fatal(err)
			}
			p[31] |= sign
			if validTrustAnchor(ed25519.PublicKey(p)) {
				t.Fatalf("accepted low-order/noncanonical anchor %x", p)
			}
		}
	}
	pub, _ := key(1)
	if !validTrustAnchor(pub) {
		t.Fatal("legitimate generated synthetic anchor rejected")
	}
}
func TestIndependentDomainSeparationAndRawBytes(t *testing.T) {
	p := fixture()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	raw = append([]byte(" \n"), raw...)
	env, pub := envelope(t, raw, 1)
	got, err := verifyEnvelopeDomain(env, pub, SignatureDomain)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("exact signed payload bytes not preserved")
	}
	if _, err = verifyEnvelopeDomain(env, pub, "TORI-OTHER-DOMAIN-V1\x00"); err == nil {
		t.Fatal("wrong domain accepted")
	}
}
func TestIndependentEmptyCDNFragmentDenied(t *testing.T) {
	p := fixture()
	from := p.Assets[0].ReleaseURL
	to := "https://release-assets.githubusercontent.com/github-production-release-asset/1518362903/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa#"
	if err := CheckReleaseRedirect(from, from, to); err == nil {
		t.Fatal("raw fragment delimiter accepted")
	}
}
