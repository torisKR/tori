package torirelease

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"runtime"
)

// InstalledIdentityDomain is distinct from the final release manifest domain.
// This identity must be signed and embedded before the installer is packaged;
// installer digests and GitHub release/asset IDs do not exist at that time.
const InstalledIdentityDomain = "TORI-INSTALLED-BUILD-IDENTITY-V1\x00"

// InstalledIdentity is the exact prepack build identity, not a release receipt.
// It deliberately has no installer hash, size, signature-evidence hash or
// GitHub release/asset ID. Including those would create a self-reference or
// require a mutable external identity. Signing and embedding it is a future
// separately reviewed native producer responsibility, not implemented here.
type InstalledIdentity struct {
	SchemaVersion      int    `json:"schema_version"`
	Repository         string `json:"repository"`
	RepositoryID       string `json:"repository_id"`
	ProductName        string `json:"product_name"`
	AppID              string `json:"app_id"`
	Target             string `json:"target"`
	Channel            string `json:"channel"`
	Version            string `json:"version"`
	BuildVersion       string `json:"build_version"`
	Tag                string `json:"tag"`
	ReleaseSequence    string `json:"release_sequence"`
	SourceCommit       string `json:"source_commit"`
	SourceTree         string `json:"source_tree"`
	SourceCIRunID      string `json:"source_ci_run_id"`
	SourceCIRunAttempt int    `json:"source_ci_run_attempt"`
	BuildRunID         string `json:"build_run_id"`
}

func validateInstalledIdentity(i *InstalledIdentity, expectedTarget string) error {
	if i == nil || i.SchemaVersion != 1 || i.Repository != Repository || i.RepositoryID != RepositoryID || i.ProductName != ProductName || i.AppID != AppID || !digest(i.SourceCommit, 40) || !digest(i.SourceTree, 40) {
		return errors.New("installed build identity mismatch")
	}
	ext, _ := signing(i.Target)
	if ext == "" || i.Target != expectedTarget {
		return errors.New("installed build target mismatch")
	}
	if _, ok := version(i.Version); !ok {
		return errors.New("invalid installed base version")
	}
	for _, id := range []string{i.ReleaseSequence, i.SourceCIRunID, i.BuildRunID} {
		if _, ok := number(id); !ok {
			return errors.New("invalid installed source/run identity")
		}
	}
	if i.SourceCIRunAttempt < 1 || i.SourceCIRunAttempt > 1000 {
		return errors.New("invalid installed source CI attempt")
	}
	build := i.Version
	switch i.Channel {
	case "stable":
	case "preview":
		build += "-preview.g" + i.SourceCommit
	default:
		return errors.New("invalid installed channel")
	}
	if i.BuildVersion != build || i.Tag != "v"+build {
		return errors.New("installed build version/tag mismatch")
	}
	return nil
}

// VerifyInstalledIdentity verifies authenticated build metadata only. For the
// actual native process, the caller MUST use immutable build-embedded bytes,
// not an environment variable, receipt file, downloaded manifest or user input.
// The expected target and trusted key come from the reviewed compiled host;
// no production trusted key or embedded identity producer exists yet.
func VerifyInstalledIdentity(raw []byte, pub ed25519.PublicKey, expectedTarget string) (*InstalledIdentity, error) {
	payload, e := verifyEnvelopeDomain(raw, pub, InstalledIdentityDomain)
	if e != nil {
		return nil, e
	}
	m, e := object(payload)
	if e != nil {
		return nil, e
	}
	if _, e = exact(m, "schema_version repository repository_id product_name app_id target channel version build_version tag release_sequence source_commit source_tree source_ci_run_id source_ci_run_attempt build_run_id"); e != nil {
		return nil, e
	}
	var i InstalledIdentity
	if e = json.Unmarshal(payload, &i); e != nil {
		return nil, e
	}
	if e = validateInstalledIdentity(&i, expectedTarget); e != nil {
		return nil, e
	}
	return &i, nil
}

// ExpectedNativeTarget maps only reviewed native targets; no environment or
// caller preference is involved when passed runtime.GOOS and runtime.GOARCH.
func ExpectedNativeTarget(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "darwin/arm64":
		return "macos-arm64"
	case "darwin/amd64":
		return "macos-x86_64"
	case "windows/amd64":
		return "windows-x64"
	case "windows/arm64":
		return "windows-arm64"
	default:
		return ""
	}
}

// VerifyEmbeddedInstalledIdentity supplies the current binary target, not a
// requested download target. The caller must still supply the reviewed
// compiled-in trust anchor and immutable build-embedded bytes. This does not
// assert that an arbitrary caller's bytes actually came from its binary.
func VerifyEmbeddedInstalledIdentity(embedded []byte, pub ed25519.PublicKey) (*InstalledIdentity, error) {
	target := ExpectedNativeTarget(runtime.GOOS, runtime.GOARCH)
	if target == "" {
		return nil, errors.New("unsupported installed host target")
	}
	return VerifyInstalledIdentity(embedded, pub, target)
}

// MatchInstalledBuild is a structural equality check between an already
// verified prepack identity and an already verified final release payload for
// the SAME build. The producer must verify actual embedding in the reviewed,
// platform-signed native installer separately. This binds all shared signed
// fields without asserting the prepack identity knows its future artifact hash.
func MatchInstalledBuild(i *InstalledIdentity, p *Payload) error {
	if i == nil {
		return errors.New("installed identity missing")
	}
	if e := validateInstalledIdentity(i, i.Target); e != nil {
		return e
	}
	if e := ValidatePayload(p); e != nil {
		return e
	}
	if i.SchemaVersion != p.SchemaVersion || i.Repository != p.Repository || i.RepositoryID != p.RepositoryID || i.ProductName != p.ProductName || i.AppID != p.AppID || i.Channel != p.Channel || i.Version != p.Version || i.BuildVersion != p.BuildVersion || i.Tag != p.Tag || i.ReleaseSequence != p.ReleaseSequence || i.SourceCommit != p.SourceCommit || i.SourceTree != p.SourceTree || i.SourceCIRunID != p.SourceCIRunID || i.SourceCIRunAttempt != p.SourceCIRunAttempt || i.BuildRunID != p.BuildRunID {
		return errors.New("installed/final release build identity mismatch")
	}
	for _, a := range p.Assets {
		if a.Target == i.Target {
			return nil
		}
	}
	return errors.New("installed target missing from final release")
}

// VerifyInstalledReleaseUpdate checks both authenticated metadata envelopes,
// independent official release/CI intent, and monotonic version/sequence from
// the trusted embedded installed identity. It only identifies a metadata
// candidate: downloaded bytes, OS signature and installer ownership must be
// independently verified, and installation is never authorized here.
func VerifyInstalledReleaseUpdate(installedRaw, remoteRaw []byte, pub ed25519.PublicKey, expectedTarget string, r Release, intent Intent) (Asset, error) {
	i, e := VerifyInstalledIdentity(installedRaw, pub, expectedTarget)
	if e != nil {
		return Asset{}, e
	}
	p, e := VerifyRelease(remoteRaw, pub, r, intent, false)
	if e != nil {
		return Asset{}, e
	}
	return CheckUpdate(p, Installed{Channel: i.Channel, Version: i.Version, ReleaseSequence: i.ReleaseSequence, SourceCommit: i.SourceCommit}, expectedTarget)
}
