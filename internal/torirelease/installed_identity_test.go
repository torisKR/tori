package torirelease

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func buildFixture() InstalledIdentity {
	return InstalledIdentity{SchemaVersion: 1, Repository: Repository, RepositoryID: RepositoryID, ProductName: ProductName, AppID: AppID, Target: "macos-arm64", Channel: "stable", Version: "1.2.2", BuildVersion: "1.2.2", Tag: "v1.2.2", ReleaseSequence: "89", SourceCommit: strings.Repeat("c", 40), SourceTree: strings.Repeat("d", 40), SourceCIRunID: "53159261801", SourceCIRunAttempt: 1, BuildRunID: "53159261802"}
}
func signedBuildRaw(t *testing.T, payload []byte, domain string, seed byte) ([]byte, ed25519.PublicKey) {
	t.Helper()
	pub, priv := key(seed)
	sig := ed25519.Sign(priv, append([]byte(domain), payload...))
	kid := sha256.Sum256(pub)
	raw, e := json.Marshal(Envelope{SchemaVersion: 1, KeyID: hex.EncodeToString(kid[:]), Payload: base64.StdEncoding.EncodeToString(payload), Signature: base64.StdEncoding.EncodeToString(sig)})
	if e != nil {
		t.Fatal(e)
	}
	return raw, pub
}
func signedBuild(t *testing.T, b InstalledIdentity) ([]byte, ed25519.PublicKey) {
	t.Helper()
	raw, e := json.Marshal(b)
	if e != nil {
		t.Fatal(e)
	}
	return signedBuildRaw(t, raw, InstalledIdentityDomain, 1)
}
func TestInstalledIdentityAuthenticAndNoCircularFields(t *testing.T) {
	b := buildFixture()
	raw, pub := signedBuild(t, b)
	v, e := VerifyInstalledIdentity(raw, pub, "macos-arm64")
	if e != nil || *v != b {
		t.Fatalf("%v %+v", e, v)
	}
	p, _ := json.Marshal(b)
	for _, forbidden := range []string{"installer_sha256", "artifact_sha256", "asset_id", "release_id", "size_bytes"} {
		if strings.Contains(string(p), forbidden) {
			t.Fatal("self-reference field")
		}
	}
}
func TestInstalledIdentityDomainSeparation(t *testing.T) {
	raw, pub := signedBuild(t, buildFixture())
	if _, e := VerifyEnvelope(raw, pub); e == nil {
		t.Fatal("install envelope accepted as release")
	}
	p, _ := json.Marshal(buildFixture())
	raw, pub = signedBuildRaw(t, p, SignatureDomain, 1)
	if _, e := VerifyInstalledIdentity(raw, pub, "macos-arm64"); e == nil {
		t.Fatal("release domain accepted")
	}
	release, pub := signed(t, fixture())
	if _, e := VerifyInstalledIdentity(release, pub, "macos-arm64"); e == nil {
		t.Fatal("release envelope accepted as installation")
	}
}
func TestInstalledIdentityWrongTargetAndKey(t *testing.T) {
	raw, pub := signedBuild(t, buildFixture())
	for _, target := range []string{"windows-x64", "linux-x64", ""} {
		if _, e := VerifyInstalledIdentity(raw, pub, target); e == nil {
			t.Fatal("unexpected target accepted")
		}
	}
	other, _ := key(2)
	if _, e := VerifyInstalledIdentity(raw, other, "macos-arm64"); e == nil {
		t.Fatal("wrong key")
	}
	if _, e := VerifyInstalledIdentity(raw, nil, "macos-arm64"); e == nil {
		t.Fatal("missing key")
	}
}
func TestInstalledIdentityFields(t *testing.T) {
	for n, mut := range map[string]func(*InstalledIdentity){"wrong repo": func(b *InstalledIdentity) { b.Repository = "other/tori" }, "wrong app": func(b *InstalledIdentity) { b.AppID = "com.other.app" }, "wrong tree": func(b *InstalledIdentity) { b.SourceTree = strings.Repeat("0", 40) }, "wrong source": func(b *InstalledIdentity) { b.SourceCommit = "abcdef" }, "wrong tag": func(b *InstalledIdentity) { b.Tag = "v1.2.1" }, "wrong build": func(b *InstalledIdentity) { b.BuildVersion = "1.2.2-dev" }, "zero sequence": func(b *InstalledIdentity) { b.ReleaseSequence = "0" }, "leading-zero sequence": func(b *InstalledIdentity) { b.ReleaseSequence = "089" }, "overflow ID": func(b *InstalledIdentity) { b.BuildRunID = "9007199254740992" }, "zero attempt": func(b *InstalledIdentity) { b.SourceCIRunAttempt = 0 }, "unknown channel": func(b *InstalledIdentity) { b.Channel = "dev" }} {
		t.Run(n, func(t *testing.T) {
			b := buildFixture()
			mut(&b)
			raw, pub := signedBuild(t, b)
			if _, e := VerifyInstalledIdentity(raw, pub, "macos-arm64"); e == nil {
				t.Fatal("invalid identity accepted")
			}
		})
	}
}
func TestInstalledIdentityUnknownAndDuplicateFields(t *testing.T) {
	p, _ := json.Marshal(buildFixture())
	for _, bad := range [][]byte{append([]byte(`{"source_commit":"`+strings.Repeat("e", 40)+`",`), p[1:]...), append([]byte(`{"asset_id":"201",`), p[1:]...), append([]byte(`{"installer_sha256":"`+h("fake")+`",`), p[1:]...), []byte(strings.Replace(string(p), `"target":`, `"Target":`, 1)), append(p, []byte(`{}`)...)} {
		raw, pub := signedBuildRaw(t, bad, InstalledIdentityDomain, 1)
		if _, e := VerifyInstalledIdentity(raw, pub, "macos-arm64"); e == nil {
			t.Fatal("loose installed identity JSON")
		}
	}
}
func TestInstalledIdentityPreview(t *testing.T) {
	b := buildFixture()
	b.Channel = "preview"
	b.BuildVersion = b.Version + "-preview.g" + b.SourceCommit
	b.Tag = "v" + b.BuildVersion
	raw, pub := signedBuild(t, b)
	if _, e := VerifyInstalledIdentity(raw, pub, b.Target); e != nil {
		t.Fatal(e)
	}
	b.BuildVersion = b.Version + "-preview.g" + b.SourceCommit[:12]
	b.Tag = "v" + b.BuildVersion
	raw, pub = signedBuild(t, b)
	if _, e := VerifyInstalledIdentity(raw, pub, b.Target); e == nil {
		t.Fatal("short preview identity")
	}
}
func TestMatchInstalledBuildAndFinalRelease(t *testing.T) {
	p := fixture()
	b := InstalledIdentity{SchemaVersion: p.SchemaVersion, Repository: p.Repository, RepositoryID: p.RepositoryID, ProductName: p.ProductName, AppID: p.AppID, Target: p.Assets[0].Target, Channel: p.Channel, Version: p.Version, BuildVersion: p.BuildVersion, Tag: p.Tag, ReleaseSequence: p.ReleaseSequence, SourceCommit: p.SourceCommit, SourceTree: p.SourceTree, SourceCIRunID: p.SourceCIRunID, SourceCIRunAttempt: p.SourceCIRunAttempt, BuildRunID: p.BuildRunID}
	if e := MatchInstalledBuild(&b, &p); e != nil {
		t.Fatal(e)
	}
	b.SourceTree = strings.Repeat("d", 40)
	if e := MatchInstalledBuild(&b, &p); e == nil {
		t.Fatal("different source tree")
	}
	b.SourceTree = p.SourceTree
	b.Target = "windows-arm64"
	if e := MatchInstalledBuild(&b, &p); e == nil {
		t.Fatal("unpublished target accepted")
	}
}
func TestVerifiedUpdateUsesInstalledIdentity(t *testing.T) {
	old, pub := signedBuild(t, buildFixture())
	p := fixture()
	raw, _ := signed(t, p)
	a, e := VerifyInstalledReleaseUpdate(old, raw, pub, "macos-arm64", releaseFixture(raw, p), intentFixture(p))
	if e != nil || a.Target != "macos-arm64" {
		t.Fatalf("%v %+v", e, a)
	}
	p.ReleaseSequence = "88"
	raw, _ = signed(t, p)
	if _, e = VerifyInstalledReleaseUpdate(old, raw, pub, "macos-arm64", releaseFixture(raw, p), intentFixture(p)); e == nil {
		t.Fatal("sequence rollback")
	}
}
func TestNativeTargetMapping(t *testing.T) {
	if ExpectedNativeTarget("darwin", "arm64") != "macos-arm64" || ExpectedNativeTarget("darwin", "amd64") != "macos-x86_64" || ExpectedNativeTarget("windows", "amd64") != "windows-x64" || ExpectedNativeTarget("windows", "arm64") != "windows-arm64" || ExpectedNativeTarget("linux", "amd64") != "" {
		t.Fatal("target mapping mismatch")
	}
}

func TestInstalledIdentityRejectsIdentityTrustAnchor(t *testing.T) {
	b, _ := json.Marshal(buildFixture())
	pub := make(ed25519.PublicKey, 32)
	pub[0] = 1
	sig := make([]byte, 64)
	sig[0] = 1
	kid := sha256.Sum256(pub)
	raw, _ := json.Marshal(Envelope{SchemaVersion: 1, KeyID: hex.EncodeToString(kid[:]), Payload: base64.StdEncoding.EncodeToString(b), Signature: base64.StdEncoding.EncodeToString(sig)})
	if _, e := VerifyInstalledIdentity(raw, pub, "macos-arm64"); e == nil {
		t.Fatal("signature-free identity point accepted")
	}
}
func TestInstalledPreviewUpdateExplicitSameChannel(t *testing.T) {
	b := buildFixture()
	b.Channel = "preview"
	b.Version = "1.2.3"
	b.BuildVersion = b.Version + "-preview.g" + b.SourceCommit
	b.Tag = "v" + b.BuildVersion
	old, pub := signedBuild(t, b)
	p := fixture()
	p.Channel = "preview"
	p.BuildVersion = p.Version + "-preview.g" + p.SourceCommit
	p.Tag = "v" + p.BuildVersion
	for n := range p.Assets {
		p.Assets[n].Filename = ExpectedFilename(p.BuildVersion, p.Assets[n].Target)
		p.Assets[n].ReleaseURL = AssetURL(p.Tag, p.Assets[n].Filename)
	}
	raw, _ := signed(t, p)
	r := releaseFixture(raw, p)
	r.Prerelease = true
	if _, e := VerifyInstalledReleaseUpdate(old, raw, pub, b.Target, r, intentFixture(p)); e != nil {
		t.Fatal(e)
	}
	p = fixture()
	raw, _ = signed(t, p)
	if _, e := VerifyInstalledReleaseUpdate(old, raw, pub, b.Target, releaseFixture(raw, p), intentFixture(p)); e == nil {
		t.Fatal("implicit preview to stable migration")
	}
}
