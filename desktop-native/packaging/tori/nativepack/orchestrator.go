package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/yetone/alma/desktop-native/packaging/tori/payloadverify"
	"github.com/yetone/alma/desktop-native/packaging/tori/stageidentity"
)

// CompleteAdmission is deliberately not implementable by receipt JSON or
// flags. There is NO production implementing verifier in source preview.
// A future trusted implementation must independently verify a signed
// prebuild admission and exact complete payload, including native modes and
// platform-specific filesystem metadata, rather than construct this from a
// partial report. This interface is package-private and used by synthetic
// orchestration tests only. Signing the final artifact is a separate stage;
// a final release manifest cannot exist before its artifact is assembled.
type completeAdmission interface {
	verifiedComplete() (completeContract, error)
}
type completeContract struct {
	Identity                                                                                                 stageidentity.Identity
	SourceCommit, SourceTree, BuildVersion                                                                   string
	PayloadManifestSHA256, InventorySHA256                                                                   string
	CommandPlanSHA256, OwnershipPlanSHA256                                                                   string
	AdmissionSignatureProofSHA256, PayloadSignatureProofSHA256, NativeLayoutProofSHA256                      string
	RedistributionProofSHA256, RuntimeAdmissionProofSHA256, OwnershipReviewProofSHA256, ToolchainProofSHA256 string
	OutputAllocationID, OutputOwnershipProofSHA256                                                           string                       // independently reviewed fresh CI-owned allocation, not a caller path
	NSISScriptReviewSHA256                                                                                   string                       // exact reviewed script + signed install broker proof; no injected source/command
	Files                                                                                                    []payloadverify.FileEvidence // exact separately reviewed inert inventory
	Ownership                                                                                                payloadverify.OwnershipPlan  // logical owned leaves, no install/delete authorization
}

// PlatformDriver is a package-private adapter boundary. No production
// runner, signer, shell, environment lookup or process implementation is
// included. Future adapters must prepare an existing disjoint CI-owned root
// from the admitted exact manifest, preserve native metadata, pin tools,
// independently verify final artifact + target proofs and fail on overwrite.
type preparedWorkspace struct {
	AllocationID, OwnershipProofSHA256, PayloadManifestSHA256, InventorySHA256, Artifact string
	SourceCommit, SourceTree, Target, BuildVersion                                       string
	NativeLayoutProofSHA256, ToolchainProofSHA256, PayloadSignatureProofSHA256           string
	NSISScriptReviewSHA256, CommandPlanSHA256, OwnershipPlanSHA256                       string
}
type platformDriver interface {
	prepareReviewed(completeContract, string) (preparedWorkspace, error)
	invokeReviewed(preparedWorkspace, command) error
	sealAndInspect(preparedWorkspace, string) (artifactCandidate, error)
}
type artifactCandidate struct {
	Artifact, Target, Version, SourceCommit, SourceTree, SHA256                                             string
	Size                                                                                                    int64
	BuildProofSHA256, RuntimeProofSHA256, InstallProofSHA256, PlatformSignatureProofSHA256, SBOMProofSHA256 string
	ReleaseReady                                                                                            bool // always false here; final signed release manifest is separate
}

// The signed admission verifier must bind the complete canonical manifest.
// This extra check prevents a changed in-memory inventory from crossing the
// orchestration boundary. It does not replace the external signed manifest.
func canonicalDigest(value any) string {
	raw, e := json.Marshal(value)
	if e != nil {
		return ""
	}
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

func inventoryDigest(files []payloadverify.FileEvidence) string { return canonicalDigest(files) }

func validateComplete(c completeContract) error {
	id := c.Identity
	if !validVersion(id, c.SourceCommit, c.BuildVersion) || !digest(c.SourceTree, hex40) || !validFiles(c.Files) {
		return errors.New("invalid complete native admission shape")
	}
	for _, s := range []string{c.PayloadManifestSHA256, c.InventorySHA256, c.CommandPlanSHA256, c.OwnershipPlanSHA256, c.AdmissionSignatureProofSHA256, c.PayloadSignatureProofSHA256, c.NativeLayoutProofSHA256, c.RedistributionProofSHA256, c.RuntimeAdmissionProofSHA256, c.OwnershipReviewProofSHA256, c.ToolchainProofSHA256, c.OutputAllocationID, c.OutputOwnershipProofSHA256} {
		if !digest(s, hex64) {
			return errors.New("missing independently reviewed admission proof")
		}
	}
	if c.InventorySHA256 != inventoryDigest(c.Files) {
		return errors.New("complete payload inventory digest changed")
	}
	if id.Windows != nil && !digest(c.NSISScriptReviewSHA256, hex64) || id.MacOS != nil && c.NSISScriptReviewSHA256 != "" {
		return errors.New("target installer review proof missing or mismatched")
	}
	if !reflect.DeepEqual(c.Ownership, completeOwnership(id, c.BuildVersion, c.Files)) {
		return errors.New("complete native ownership differs from disabled exact version-scoped leaf plan")
	}
	if c.OwnershipPlanSHA256 != canonicalDigest(c.Ownership) ||
		c.CommandPlanSHA256 != canonicalDigest(toolPlan(id, artifactName(id, c.BuildVersion), c.Files)) {
		return errors.New("reviewed native ownership or fixed command plan digest differs")
	}
	fixed := exactRows(id)
	seen := map[string]bool{}
	fixedSeen := map[string]bool{}
	for _, f := range c.Files {
		if role, present := fixed[f.Path]; present {
			if role != f.Role {
				return errors.New("required native leaf role mismatch")
			}
			seen[role] = true
			fixedSeen[f.Path] = true
			continue
		}
		// Complete server/runtime files must stay in the independently named
		// backend subtree. Exact contents are bound by the future signed manifest.
		switch f.Role {
		case "node-server", "node-worker", "dependency", "native-dependency":
			if !strings.HasPrefix(f.Path, id.BackendDirectory+"/") {
				return errors.New("complete backend leaf outside owned server path")
			}
		case "desktop-resource":
			prefix := "resources/"
			if id.MacOS != nil {
				prefix = "Tori.app/Contents/Resources/"
			}
			if !strings.HasPrefix(f.Path, prefix) || strings.HasPrefix(f.Path, id.BackendDirectory+"/") {
				return errors.New("desktop resource outside owned resource path")
			}
		case "bundle-signature":
			if id.MacOS == nil || !strings.HasPrefix(f.Path, "Tori.app/Contents/_CodeSignature/") {
				return errors.New("bundle signature outside owned signature path")
			}
		default:
			return errors.New("unknown complete native role")
		}
		seen[f.Role] = true
	}
	for p := range fixed {
		if !fixedSeen[p] {
			return errors.New("missing required native leaf")
		}
	}
	for _, role := range []string{"node-server", "node-worker", "dependency", "native-dependency"} {
		if !seen[role] {
			return errors.New("missing required complete Node runtime role")
		}
	}
	if id.MacOS != nil && !seen["bundle-signature"] {
		return errors.New("missing native bundle signature inventory")
	}
	return nil
}

// runAdmitted defines the exact ordered production orchestration boundary
// once a reviewed complete admission and native executor exist. No current
// CLI path calls it, and no current admission/driver is implemented outside
// tests. All proof digests below bind identities, not independently prove OS
// signatures. The future driver must perform native proofs itself.
func runAdmitted(a completeAdmission, driver platformDriver) (artifactCandidate, error) {
	var none artifactCandidate
	if a == nil || driver == nil {
		return none, errPreview
	}
	c, e := a.verifiedComplete()
	if e != nil {
		return none, e
	}
	if e = validateComplete(c); e != nil {
		return none, e
	}
	artifact := artifactName(c.Identity, c.BuildVersion)
	// Freeze argv before handing the contract to the driver; no caller
	// command, output path, installer flags, tool path or environment.
	commands := toolPlan(c.Identity, artifact, c.Files)
	work, e := driver.prepareReviewed(c, artifact)
	if e != nil {
		return none, e
	}
	wantWork := preparedWorkspace{
		AllocationID: c.OutputAllocationID, OwnershipProofSHA256: c.OutputOwnershipProofSHA256,
		PayloadManifestSHA256: c.PayloadManifestSHA256, InventorySHA256: c.InventorySHA256, Artifact: artifact,
		SourceCommit: c.SourceCommit, SourceTree: c.SourceTree, Target: c.Identity.Target, BuildVersion: c.BuildVersion,
		NativeLayoutProofSHA256: c.NativeLayoutProofSHA256, ToolchainProofSHA256: c.ToolchainProofSHA256,
		PayloadSignatureProofSHA256: c.PayloadSignatureProofSHA256, NSISScriptReviewSHA256: c.NSISScriptReviewSHA256,
		CommandPlanSHA256: c.CommandPlanSHA256, OwnershipPlanSHA256: c.OwnershipPlanSHA256,
	}
	if work != wantWork {
		return none, errors.New("prepared workspace does not match admitted private output allocation, payload, target proof or reviewed plan")
	}
	for _, step := range commands {
		if e = driver.invokeReviewed(work, step); e != nil {
			return none, e
		}
	}
	final, e := driver.sealAndInspect(work, artifact)
	if e != nil {
		return none, e
	}
	if final.ReleaseReady || final.Artifact != artifact || final.Target != c.Identity.Target || final.Version != c.BuildVersion || final.SourceCommit != c.SourceCommit || final.SourceTree != c.SourceTree || final.Size <= 0 || final.Size > 4<<30 {
		return none, errors.New("artifact receipt identity mismatch")
	}
	for _, s := range []string{final.SHA256, final.BuildProofSHA256, final.RuntimeProofSHA256, final.InstallProofSHA256, final.PlatformSignatureProofSHA256, final.SBOMProofSHA256} {
		if !digest(s, hex64) {
			return none, errors.New("missing exact artifact verification proof")
		}
	}
	return final, nil
}
