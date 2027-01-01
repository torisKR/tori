package main

import (
	"errors"
	"reflect"
	"sort"
	"testing"

	"github.com/yetone/alma/desktop-native/packaging/tori/payloadverify"
)

type testAdmission struct {
	c   completeContract
	err error
}

func (a testAdmission) verifiedComplete() (completeContract, error) { return a.c, a.err }

type testDriver struct {
	events          []string
	commands        []command
	failAt          int
	final           artifactCandidate
	badWorkspace    bool
	mutateWorkspace func(*preparedWorkspace)
}

func (x *testDriver) prepareReviewed(c completeContract, artifact string) (preparedWorkspace, error) {
	x.events = append(x.events, "prepare:"+artifact)
	if x.failAt == len(x.events) {
		return preparedWorkspace{}, errors.New("prepare failed")
	}
	w := preparedWorkspace{
		AllocationID: c.OutputAllocationID, OwnershipProofSHA256: c.OutputOwnershipProofSHA256,
		PayloadManifestSHA256: c.PayloadManifestSHA256, InventorySHA256: c.InventorySHA256, Artifact: artifact,
		SourceCommit: c.SourceCommit, SourceTree: c.SourceTree, Target: c.Identity.Target, BuildVersion: c.BuildVersion,
		NativeLayoutProofSHA256: c.NativeLayoutProofSHA256, ToolchainProofSHA256: c.ToolchainProofSHA256,
		PayloadSignatureProofSHA256: c.PayloadSignatureProofSHA256, NSISScriptReviewSHA256: c.NSISScriptReviewSHA256,
		CommandPlanSHA256: c.CommandPlanSHA256, OwnershipPlanSHA256: c.OwnershipPlanSHA256,
	}
	if x.badWorkspace {
		w.AllocationID = d("1")
	}
	if x.mutateWorkspace != nil {
		x.mutateWorkspace(&w)
	}
	return w, nil
}

func (x *testDriver) invokeReviewed(w preparedWorkspace, s command) error {
	x.events = append(x.events, s.Tool)
	x.commands = append(x.commands, s)
	if x.failAt == len(x.events) {
		return errors.New("step failed")
	}
	return nil
}
func (x *testDriver) sealAndInspect(w preparedWorkspace, artifact string) (artifactCandidate, error) {
	x.events = append(x.events, "inspect:"+artifact)
	if x.failAt == len(x.events) {
		return artifactCandidate{}, errors.New("inspection failed")
	}
	return x.final, nil
}
func syntheticComplete(t *testing.T, target string) (completeContract, artifactCandidate) {
	q, r := reportFor(t, target)
	id := q.Identity
	files := append([]payloadverify.FileEvidence(nil), r.Files...)
	for _, kv := range [][2]string{{"node-server", "server/server.cjs"}, {"node-worker", "server/workers/a.cjs"}, {"dependency", "node_modules/one/index.js"}, {"native-dependency", "node_modules/two/native.node"}} {
		files = append(files, payloadverify.FileEvidence{Role: kv[0], Path: id.BackendDirectory + "/" + kv[1], SHA256: d("1"), Size: 10, Mode: "0600"})
	}
	if id.MacOS != nil {
		files = append(files, payloadverify.FileEvidence{Role: "bundle-signature", Path: "Tori.app/Contents/_CodeSignature/CodeResources", SHA256: d("2"), Size: 10, Mode: "0600"})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	c := completeContract{Identity: id, SourceCommit: commit, SourceTree: tree, BuildVersion: "0.1.0-preview.g" + commit, PayloadManifestSHA256: d("3"), AdmissionSignatureProofSHA256: d("4"), RedistributionProofSHA256: d("5"), RuntimeAdmissionProofSHA256: d("6"), OwnershipReviewProofSHA256: d("7"), ToolchainProofSHA256: d("8"), Files: files, Ownership: completeOwnership(id, "0.1.0-preview.g"+commit, files)}
	c.InventorySHA256 = inventoryDigest(files)
	c.CommandPlanSHA256 = canonicalDigest(toolPlan(id, artifactName(id, c.BuildVersion), files))
	c.OwnershipPlanSHA256 = canonicalDigest(c.Ownership)
	c.PayloadSignatureProofSHA256 = d("0")[:63] + "1"
	c.NativeLayoutProofSHA256 = d("a")
	c.OutputAllocationID = d("b")
	c.OutputOwnershipProofSHA256 = d("c")
	if id.Windows != nil {
		c.NSISScriptReviewSHA256 = d("9")
	}
	f := artifactCandidate{Artifact: artifactName(id, c.BuildVersion), Target: target, Version: c.BuildVersion, SourceCommit: commit, SourceTree: tree, SHA256: d("a"), Size: 100, BuildProofSHA256: d("b"), RuntimeProofSHA256: d("c"), InstallProofSHA256: d("d"), PlatformSignatureProofSHA256: d("e"), SBOMProofSHA256: d("f")}
	return c, f
}
func TestToriNativeRecipeAdmittedSequenceSyntheticOnly(t *testing.T) {
	for _, target := range []string{"macos-arm64", "windows-x64"} {
		t.Run(target, func(t *testing.T) {
			c, f := syntheticComplete(t, target)
			want := toolPlan(c.Identity, f.Artifact, c.Files)
			x := &testDriver{final: f}
			got, e := runAdmitted(testAdmission{c: c}, x)
			if e != nil || got != f || got.ReleaseReady || !reflect.DeepEqual(x.commands, want) || len(x.events) != len(want)+2 {
				t.Fatalf("unexpected synthetic sequence: %v %v", x.events, e)
			}
			for i := 1; i <= len(want)+2; i++ {
				x := &testDriver{final: f, failAt: i}
				got, e := runAdmitted(testAdmission{c: c}, x)
				if e == nil || got != (artifactCandidate{}) || len(x.events) != i {
					t.Fatalf("step %d did not stop: %v %v", i, x.events, e)
				}
			}
		})
	}
}
func TestToriNativeRecipeAdmittedNegatives(t *testing.T) {
	for _, target := range []string{"macos-arm64", "windows-x64"} {
		for _, m := range []struct {
			name string
			mut  func(*completeContract)
		}{
			{"wrong target", func(c *completeContract) { c.Identity.Name = "Alma" }},
			{"wrong tree", func(c *completeContract) { c.SourceTree = "" }},
			{"missing payload signature", func(c *completeContract) { c.PayloadSignatureProofSHA256 = "" }}, {"missing output proof", func(c *completeContract) { c.OutputOwnershipProofSHA256 = "" }}, {"changed inventory", func(c *completeContract) { c.Files[0].SHA256 = d("4") }}, {"missing signed admission", func(c *completeContract) { c.AdmissionSignatureProofSHA256 = "" }},
			{"missing native proof", func(c *completeContract) { c.RuntimeAdmissionProofSHA256 = "" }},
			{"missing toolchain", func(c *completeContract) { c.ToolchainProofSHA256 = "" }},
			{"partial", func(c *completeContract) { _, r := reportFor(t, target); c.Files = r.Files; c.Ownership = r.Ownership }},
			{"unsafe owner", func(c *completeContract) { c.Ownership.RemovePriorInstall = true }},
			{"unsafe resource", func(c *completeContract) { c.Files[0].Path = "Alma.exe"; c.Files[0].Role = "desktop-resource" }},
			{"legacy backend alias", func(c *completeContract) {
				for i := range c.Files {
					if c.Files[i].Role == "node-server" {
						c.Files[i].Path = "alma-server/server.cjs"
						break
					}
				}
			}},
		} {
			t.Run(target+"/"+m.name, func(t *testing.T) {
				c, f := syntheticComplete(t, target)
				m.mut(&c)
				x := &testDriver{final: f}
				got, e := runAdmitted(testAdmission{c: c}, x)
				if e == nil || got != (artifactCandidate{}) || len(x.events) != 0 {
					t.Fatal("invalid admission invoked tools", e, x.events)
				}
			})
		}
		for _, m := range []struct {
			name string
			mut  func(*artifactCandidate)
		}{
			{"name", func(f *artifactCandidate) { f.Artifact = "Alma.exe" }},
			{"version", func(f *artifactCandidate) { f.Version = "0.1.0" }},
			{"source", func(f *artifactCandidate) { f.SourceCommit = tree }},
			{"tree", func(f *artifactCandidate) { f.SourceTree = commit }},
			{"target", func(f *artifactCandidate) { f.Target = "windows-arm64" }},
			{"hash", func(f *artifactCandidate) { f.SHA256 = "" }},
			{"native proof", func(f *artifactCandidate) { f.PlatformSignatureProofSHA256 = "" }},
			{"install proof", func(f *artifactCandidate) { f.InstallProofSHA256 = "" }},
			{"runtime proof", func(f *artifactCandidate) { f.RuntimeProofSHA256 = "" }},
			{"release", func(f *artifactCandidate) { f.ReleaseReady = true }},
			{"size", func(f *artifactCandidate) { f.Size = 0 }},
		} {
			t.Run(target+"/artifact/"+m.name, func(t *testing.T) {
				c, f := syntheticComplete(t, target)
				m.mut(&f)
				x := &testDriver{final: f}
				got, e := runAdmitted(testAdmission{c: c}, x)
				if e == nil || got != (artifactCandidate{}) {
					t.Fatal("invalid artifact returned", got, e)
				}
			})
		}
	}
	c, f := syntheticComplete(t, "windows-x64")
	c.NSISScriptReviewSHA256 = ""
	x := &testDriver{final: f}
	if _, e := runAdmitted(testAdmission{c: c}, x); e == nil || len(x.events) != 0 {
		t.Fatal("missing Windows broker review accepted")
	}
	valid, final := syntheticComplete(t, "windows-x64")
	wrongWork := &testDriver{final: final, badWorkspace: true}
	if _, e := runAdmitted(testAdmission{c: valid}, wrongWork); e == nil || len(wrongWork.events) != 1 {
		t.Fatal("wrong prepared allocation invoked tool")
	}
	if _, e := runAdmitted(nil, x); e != errPreview {
		t.Fatal("nil admission not denied")
	}
	if _, e := runAdmitted(testAdmission{err: errors.New("no authority")}, x); e == nil || len(x.events) != 0 {
		t.Fatal("failed authority bypassed")
	}
}

// A complete Windows admission must describe the exact version directory;
// an inactive partial ownership report may still describe the base root.
func TestToriNativeRecipeCompleteWindowsVersionOwnership(t *testing.T) {
	c, f := syntheticComplete(t, "windows-x64")
	want := c.Identity.Windows.InstallRoot + "\\versions\\" + c.BuildVersion
	if c.Ownership.InstallRoot != want {
		t.Fatalf("complete Windows ownership not version-scoped: %q, want %q", c.Ownership.InstallRoot, want)
	}
	c.Ownership.InstallRoot = c.Identity.Windows.InstallRoot
	c.OwnershipPlanSHA256 = canonicalDigest(c.Ownership)
	x := &testDriver{final: f}
	if _, e := runAdmitted(testAdmission{c: c}, x); e == nil || len(x.events) != 0 {
		t.Fatal("unversioned complete ownership accepted", e, x.events)
	}
}

func TestToriNativeRecipePreparedWorkspaceExplicitProofBindings(t *testing.T) {
	for _, field := range []string{"NativeLayoutProofSHA256", "ToolchainProofSHA256", "PayloadSignatureProofSHA256", "NSISScriptReviewSHA256", "CommandPlanSHA256", "OwnershipPlanSHA256"} {
		if _, exists := reflect.TypeOf(preparedWorkspace{}).FieldByName(field); !exists {
			t.Errorf("prepared workspace lacks %s binding", field)
		}
	}
}

func TestToriNativeRecipePreparedWorkspaceMismatchesStopBeforeTools(t *testing.T) {
	for _, target := range []string{"macos-arm64", "windows-x64"} {
		for _, field := range []string{"SourceCommit", "SourceTree", "Target", "BuildVersion", "NativeLayoutProofSHA256", "ToolchainProofSHA256", "PayloadSignatureProofSHA256", "NSISScriptReviewSHA256", "CommandPlanSHA256", "OwnershipPlanSHA256"} {
			t.Run(target+"/"+field, func(t *testing.T) {
				c, f := syntheticComplete(t, target)
				x := &testDriver{final: f, mutateWorkspace: func(w *preparedWorkspace) {
					reflect.ValueOf(w).Elem().FieldByName(field).SetString("different")
				}}
				got, e := runAdmitted(testAdmission{c: c}, x)
				if e == nil || got != (artifactCandidate{}) || len(x.events) != 1 {
					t.Fatal("mismatched workspace invoked tools", e, x.events)
				}
			})
		}
	}
}

func TestToriNativeRecipeAdmissionPlanDigestsBeforeWorkspace(t *testing.T) {
	for _, target := range []string{"macos-arm64", "windows-x64"} {
		for _, field := range []string{"CommandPlanSHA256", "OwnershipPlanSHA256"} {
			t.Run(target+"/"+field, func(t *testing.T) {
				c, f := syntheticComplete(t, target)
				reflect.ValueOf(&c).Elem().FieldByName(field).SetString(d("f"))
				x := &testDriver{final: f}
				got, e := runAdmitted(testAdmission{c: c}, x)
				if e == nil || got != (artifactCandidate{}) || len(x.events) != 0 {
					t.Fatal("changed admitted plan digest invoked workspace", e, x.events)
				}
			})
		}
	}
}
