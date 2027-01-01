package toriupdate

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
)

func TestIndependentNoSignedLocalEvidence(t *testing.T) {
	p := fixturePayload("0.2.0")
	e := signRaw(enc(p))
	tr := fixtureTransport(t, fixtureOpts{manifest: e, release: fixtureRelease(p, e)})
	l := LocalBuild{ProductName: "Tori", AppID: "com.toris.tori.native", Version: "0.1.0", Target: "macos-arm64", NativeIdentityVerified: true}
	r := check(context.Background(), l, syntheticPublic, tr)
	if r.Status == SignedCandidate || tr.count() != 0 {
		t.Fatalf("numeric package identity without signed channel/source/sequence accepted: %v, requests=%d", r.Status, tr.count())
	}
}
func TestIndependentCurrentRequiresExactInstalledIdentity(t *testing.T) {
	p := fixturePayload("0.1.0")
	e := signRaw(enc(p))
	tr := fixtureTransport(t, fixtureOpts{manifest: e, release: fixtureRelease(p, e)})
	l := LocalBuild{ProductName: "Tori", AppID: "com.toris.tori.native", Version: "0.1.0", Target: "macos-arm64", NativeIdentityVerified: true}
	r := check(context.Background(), l, syntheticPublic, tr)
	if r.Status == Current || tr.count() != 0 {
		t.Fatalf("numeric package identity alone reported current: %v, requests=%d", r.Status, tr.count())
	}
}

func signedRemote(t *testing.T, p map[string]any, o fixtureOpts) *localTransport {
	t.Helper()
	e := signRaw(enc(p))
	o.manifest = e
	o.release = fixtureRelease(p, e)
	if o.commit == "" {
		o.commit = str(p, "source_commit")
	}
	return fixtureTransport(t, o)
}
func TestIndependentSignedLocalChannelAndSourceSequence(t *testing.T) {
	for _, kind := range []string{"none", "preview channel", "wrong signed version", "wrong signature", "target absent", "malformed source", "zero sequence", "same-version different signed release", "new version equal sequence", "new version lower sequence", "new version same source", "tree mismatch", "commit mismatch"} {
		t.Run(kind, func(t *testing.T) {
			local := localStable()
			p := fixturePayload("0.2.0")
			o := fixtureOpts{}
			installed := fixturePayload(local.Version)
			installed["source_commit"] = strings.Repeat("e", 40)
			installed["source_tree"] = strings.Repeat("f", 40)
			installed["release_sequence"] = "40"
			switch kind {
			case "none":
				local.SignedInstalledIdentity = nil
			case "preview channel":
				installed["channel"] = "preview"
				installed["build_version"] = "0.1.0-preview.g" + strings.Repeat("e", 40)
				local.SignedInstalledIdentity = signInstalledFixture(installed, local.Target, syntheticPrivate)
			case "wrong signed version":
				local.SignedInstalledIdentity = signInstalledFixture(fixturePayload("0.1.1"), local.Target, syntheticPrivate)
			case "wrong signature":
				local.SignedInstalledIdentity = signInstalledFixture(installed, local.Target, ed25519.NewKeyFromSeed(bytes.Repeat([]byte{5}, 32)))
			case "target absent":
				local.Target = "macos-x86_64"
			case "malformed source":
				installed["source_commit"] = "bad"
				local.SignedInstalledIdentity = signInstalledFixture(installed, local.Target, syntheticPrivate)
			case "zero sequence":
				installed["release_sequence"] = "0"
				local.SignedInstalledIdentity = signInstalledFixture(installed, local.Target, syntheticPrivate)
			case "same-version different signed release":
				p = fixturePayload("0.1.0")
			case "new version equal sequence":
				p["release_sequence"] = "40"
			case "new version lower sequence":
				p["release_sequence"] = "39"
			case "new version same source":
				p["source_commit"] = strings.Repeat("e", 40)
			case "tree mismatch":
				o.treeWrong = true
			case "commit mismatch":
				o.commitWrong = true
			}
			tr := signedRemote(t, p, o)
			r := check(context.Background(), local, syntheticPublic, tr)
			if r.Status == SignedCandidate || r.Status == Current || r.InstallReady() || r.HasVerifiedObservation() {
				t.Fatalf("unsafe local/remote metadata accepted: %+v", r)
			}
			switch kind {
			case "none", "preview channel", "wrong signed version", "wrong signature", "target absent", "malformed source", "zero sequence":
				if tr.count() != 0 || r.Status != InstalledIdentityUnavailable {
					t.Fatalf("unverified local metadata reached HTTP: %v requests %d", r.Status, tr.count())
				}
			}
		})
	}
}
func TestIndependentExactCurrentAndObservedHighWater(t *testing.T) {
	local := localStable()
	installed := fixturePayload(local.Version)
	installed["source_commit"] = strings.Repeat("e", 40)
	installed["source_tree"] = strings.Repeat("f", 40)
	installed["release_sequence"] = "40"
	tr := signedRemote(t, installed, fixtureOpts{})
	cur := check(context.Background(), local, syntheticPublic, tr)
	if cur.Status != Current || !cur.HasVerifiedObservation() || cur.InstallReady() {
		t.Fatalf("exact installed Current rejected: %+v", cur)
	}
	local.PreviousObservation = cur
	first := fixturePayload("0.3.0")
	first["release_sequence"] = "45"
	first["source_commit"] = strings.Repeat("c", 40)
	r := check(context.Background(), local, syntheticPublic, signedRemote(t, first, fixtureOpts{}))
	if r.Status != SignedCandidate || !r.HasVerifiedObservation() {
		t.Fatalf("valid advancing candidate refused: %+v", r)
	}
	local.PreviousObservation = r
	for _, x := range []struct{ name, version, seq, source string }{
		{"older previously observed version", "0.2.0", "44", "b"},
		{"lower sequence even newer version", "0.4.0", "44", "b"},
		{"same sequence even newer version", "0.4.0", "45", "b"},
		{"same source even newer version", "0.4.0", "46", "c"},
		{"same version different signed release", "0.3.0", "46", "b"},
	} {
		t.Run(x.name, func(t *testing.T) {
			p := fixturePayload(x.version)
			p["release_sequence"] = x.seq
			p["source_commit"] = strings.Repeat(x.source, 40)
			r := check(context.Background(), local, syntheticPublic, signedRemote(t, p, fixtureOpts{}))
			if r.Status != VerificationFailed || r.HasVerifiedObservation() {
				t.Fatalf("high-water regression accepted: %+v", r)
			}
		})
	}
	// Exact repeat is allowed without sequence inflation.
	again := check(context.Background(), local, syntheticPublic, signedRemote(t, first, fixtureOpts{}))
	if again.Status != SignedCandidate || !again.HasVerifiedObservation() {
		t.Fatal("exact immutable repeat refused")
	}
	next := fixturePayload("0.4.0")
	next["release_sequence"] = "46"
	next["source_commit"] = strings.Repeat("d", 40)
	newer := check(context.Background(), local, syntheticPublic, signedRemote(t, next, fixtureOpts{}))
	if newer.Status != SignedCandidate || !newer.HasVerifiedObservation() {
		t.Fatal("strictly newer source/version/sequence refused")
	}
	// An observation for another installed receipt is not reusable.
	another := localStableVersion("0.1.1")
	another.PreviousObservation = again
	fake := signedRemote(t, next, fixtureOpts{})
	if bad := check(context.Background(), another, syntheticPublic, fake); bad.Status != VerificationFailed || fake.count() != 0 {
		t.Fatal("foreign observation reached HTTP")
	}
}

func TestIndependentRejectNoncanonicalAndLowOrderTrustAnchors(t *testing.T) {
	// Go's ordinary Verify accepts the identity-point forged signature for
	// arbitrary message. A reviewed non-small-order anchor must be required.
	identity := make(ed25519.PublicKey, 32)
	identity[0] = 1
	forged := make([]byte, 64)
	forged[0] = 1
	payload := enc(fixturePayload("0.2.0"))
	if !ed25519.Verify(identity, append([]byte(domain), payload...), forged) {
		t.Fatal("fixture no longer demonstrates standard weak anchor acceptance")
	}
	envelope := enc(map[string]any{"schema_version": 1, "key_id": digest(identity), "payload": base64.StdEncoding.EncodeToString(payload), "signature": base64.StdEncoding.EncodeToString(forged)})
	if _, _, ok := verifyEnvelope(envelope, identity); ok {
		t.Fatal("weak anchor accepted forged envelope")
	}
	for _, v := range []string{strings.Repeat("00", 32), "01" + strings.Repeat("00", 31), "ec" + strings.Repeat("ff", 30) + "7f", "ed" + strings.Repeat("ff", 30) + "7f", "ee" + strings.Repeat("ff", 30) + "7f", strings.Repeat("ff", 31) + "7f", "26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05", "c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a"} {
		key, e := hex.DecodeString(v)
		if e != nil {
			t.Fatal(e)
		}
		for _, sign := range []byte{0, 0x80} {
			b := append([]byte(nil), key...)
			b[31] |= sign
			if validPublicKey(ed25519.PublicKey(b)) {
				t.Fatalf("untrusted low-order/noncanonical key accepted %x", b)
			}
		}
	}
	if !validPublicKey(syntheticPublic) {
		t.Fatal("valid deterministic fixture key refused")
	}
	tr := signedRemote(t, fixturePayload("0.2.0"), fixtureOpts{})
	if got := check(context.Background(), localStable(), identity, tr); got.Status != TrustUnavailable || tr.count() != 0 {
		t.Fatal("weak trust anchor reached HTTP")
	}
}

func TestIndependentReleaseAndInstalledDomainsAreDistinct(t *testing.T) {
	l := localStable()
	p := fixturePayload("0.1.0")
	p["source_commit"] = strings.Repeat("e", 40)
	p["source_tree"] = strings.Repeat("f", 40)
	p["release_sequence"] = "40"
	// A signed final release envelope cannot be reused as pre-package identity.
	l.SignedInstalledIdentity = signRaw(enc(p))
	tr := signedRemote(t, fixturePayload("0.2.0"), fixtureOpts{})
	if r := check(context.Background(), l, syntheticPublic, tr); r.Status != InstalledIdentityUnavailable || tr.count() != 0 {
		t.Fatal("final release envelope reused as installed identity")
	}
	l = localStable()
	if _, _, ok := verifyEnvelope(l.SignedInstalledIdentity, syntheticPublic); ok {
		t.Fatal("prepackage envelope reused as final release")
	}
	// Same source/tree/version/sequence but different signed CI/build
	// identity is not Current, nor is it a candidate.
	for _, field := range []string{"source_ci_run_id", "source_ci_run_attempt", "build_run_id", "source_tree"} {
		t.Run(field, func(t *testing.T) {
			remote := fixturePayload("0.1.0")
			remote["source_commit"] = strings.Repeat("e", 40)
			remote["source_tree"] = strings.Repeat("f", 40)
			remote["release_sequence"] = "40"
			switch field {
			case "source_ci_run_attempt":
				remote[field] = 2
			case "source_tree":
				remote[field] = strings.Repeat("c", 40)
			default:
				remote[field] = "999"
			}
			r := check(context.Background(), localStable(), syntheticPublic, signedRemote(t, remote, fixtureOpts{}))
			if r.Status != VerificationFailed || r.HasVerifiedObservation() {
				t.Fatalf("mismatching signed build identity %s reported %+v", field, r)
			}
		})
	}
}
