package torirelease

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeCandidate(t *testing.T) (Candidate, CandidateIntent, string) {
	t.Helper()
	p := fixture()
	c := Candidate{SchemaVersion: 1, Repository: Repository, RepositoryID: RepositoryID, ProductName: ProductName, AppID: AppID, Channel: p.Channel, Version: p.Version, BuildVersion: p.BuildVersion, Tag: p.Tag, ReleaseSequence: p.ReleaseSequence, SourceCommit: p.SourceCommit, SourceTree: p.SourceTree, SourceCIRunID: p.SourceCIRunID, SourceCIRunAttempt: p.SourceCIRunAttempt, BuildRunID: p.BuildRunID}
	root := t.TempDir()
	for _, pa := range p.Assets {
		a := CandidateAsset{Target: pa.Target, Role: pa.Role, Filename: pa.Filename, PlatformSigning: pa.PlatformSigning}
		b := []byte("synthetic not an installer " + a.Target)
		a.SizeBytes = int64(len(b))
		a.SHA256 = sha(b)
		if err := os.WriteFile(filepath.Join(root, a.Filename), b, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(root, a.Target), 0700); err != nil {
			t.Fatal(err)
		}
		for _, n := range receiptNames {
			r := Receipt{SchemaVersion: 1, Kind: n, RepositoryID: RepositoryID, SourceCommit: c.SourceCommit, SourceTree: c.SourceTree, SourceCIRunID: c.SourceCIRunID, SourceCIRunAttempt: c.SourceCIRunAttempt, BuildRunID: c.BuildRunID, ReleaseSequence: c.ReleaseSequence, Version: c.Version, BuildVersion: c.BuildVersion, Tag: c.Tag, Channel: c.Channel, Target: a.Target, ArtifactSHA256: a.SHA256, ArtifactSizeBytes: a.SizeBytes, ProofSHA256: h("synthetic opaque transcript " + n)}
			raw, _ := json.Marshal(r)
			setEvidence(&a.Evidence, n, sha(raw))
			if e := os.WriteFile(filepath.Join(root, a.Target, n+".json"), raw, 0600); e != nil {
				t.Fatal(e)
			}
		}
		c.Assets = append(c.Assets, a)
	}
	i := CandidateIntent{MainCommit: c.SourceCommit, MainTree: c.SourceTree, SourceVersion: c.Version, Channel: c.Channel, Tag: c.Tag, SourceCIRunID: c.SourceCIRunID, SourceCIRunAttempt: c.SourceCIRunAttempt, BuildRunID: c.BuildRunID, ReleaseSequence: c.ReleaseSequence}
	return c, i, root
}
func TestCandidateStructureOnly(t *testing.T) {
	c, i, r := makeCandidate(t)
	raw, _ := json.Marshal(c)
	p, e := ParseCandidate(raw)
	if e != nil {
		t.Fatal(e)
	}
	v, e := VerifyCandidateStructure(p, i, r)
	if e != nil {
		t.Fatal(e)
	}
	if !v.StructureAndBytesMatch || v.NativeProducerVerified || v.ReleaseReady {
		t.Fatalf("incorrect readiness %+v", v)
	}
}
func TestCandidateFileNegative(t *testing.T) {
	for n, mut := range map[string]func(*Candidate, *CandidateIntent, string){"missing artifact": func(c *Candidate, i *CandidateIntent, r string) {
		_ = os.Remove(filepath.Join(r, c.Assets[0].Filename))
	}, "tampered artifact": func(c *Candidate, i *CandidateIntent, r string) {
		_ = os.WriteFile(filepath.Join(r, c.Assets[0].Filename), []byte("tampered"), 0600)
	}, "missing receipt": func(c *Candidate, i *CandidateIntent, r string) {
		_ = os.Remove(filepath.Join(r, c.Assets[0].Target, "build.json"))
	}, "tampered receipt": func(c *Candidate, i *CandidateIntent, r string) {
		_ = os.WriteFile(filepath.Join(r, c.Assets[0].Target, "build.json"), []byte("{}"), 0600)
	}, "wrong source": func(c *Candidate, i *CandidateIntent, r string) { i.MainCommit = strings.Repeat("d", 40) }, "wrong CI": func(c *Candidate, i *CandidateIntent, r string) { i.SourceCIRunID = "999" }, "extra file": func(c *Candidate, i *CandidateIntent, r string) {
		_ = os.WriteFile(filepath.Join(r, "unexpected"), []byte("x"), 0600)
	}, "extra receipt": func(c *Candidate, i *CandidateIntent, r string) {
		_ = os.WriteFile(filepath.Join(r, c.Assets[0].Target, "unknown.json"), []byte("x"), 0600)
	}, "asset symlink": func(c *Candidate, i *CandidateIntent, r string) {
		n := filepath.Join(r, c.Assets[0].Filename)
		b, _ := os.ReadFile(n)
		p := filepath.Join(t.TempDir(), "alias")
		_ = os.WriteFile(p, b, 0600)
		_ = os.Remove(n)
		_ = os.Symlink(p, n)
	}, "asset hardlink": func(c *Candidate, i *CandidateIntent, r string) {
		n := filepath.Join(r, c.Assets[0].Filename)
		p := filepath.Join(t.TempDir(), "alias")
		_ = os.Link(n, p)
	}, "filename traversal": func(c *Candidate, i *CandidateIntent, r string) { c.Assets[0].Filename = "../" + c.Assets[0].Filename }} {
		t.Run(n, func(t *testing.T) {
			c, i, r := makeCandidate(t)
			mut(&c, &i, r)
			if _, e := VerifyCandidateStructure(&c, i, r); e == nil {
				t.Fatal("accepted invalid candidate")
			}
		})
	}
}
func TestCandidateReceiptWrongArtifactEvenRehashed(t *testing.T) {
	c, i, root := makeCandidate(t)
	a := &c.Assets[0]
	p := filepath.Join(root, a.Target, "build.json")
	raw, _ := os.ReadFile(p)
	var r Receipt
	_ = json.Unmarshal(raw, &r)
	r.ArtifactSHA256 = h("other artifact")
	raw, _ = json.Marshal(r)
	a.Evidence.BuildSHA256 = sha(raw)
	_ = os.WriteFile(p, raw, 0600)
	if _, e := VerifyCandidateStructure(&c, i, root); e == nil {
		t.Fatal("accepted wrong source/artifact despite digest recompute")
	}
}
func setEvidence(e *Evidence, n, v string) {
	switch n {
	case "build":
		e.BuildSHA256 = v
	case "runtime-smoke":
		e.RuntimeSmokeSHA256 = v
	case "install-smoke":
		e.InstallSmokeSHA256 = v
	case "platform-signature":
		e.PlatformSignatureSHA256 = v
	case "sbom":
		e.SBOMSHA256 = v
	}
}

func TestIndependentCandidateOwnerControlRefused(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(Candidate, string) (string, error)
	}{
		{"writable-root", func(c Candidate, r string) (string, error) { return r, os.Chmod(r, 0777) }},
		{"writable-target-dir", func(c Candidate, r string) (string, error) {
			return r, os.Chmod(filepath.Join(r, c.Assets[0].Target), 0777)
		}},
		{"writable-artifact", func(c Candidate, r string) (string, error) {
			return r, os.Chmod(filepath.Join(r, c.Assets[0].Filename), 0666)
		}},
		{"writable-receipt", func(c Candidate, r string) (string, error) {
			return r, os.Chmod(filepath.Join(r, c.Assets[0].Target, "build.json"), 0666)
		}},
		{"writable-immediate-parent", func(c Candidate, r string) (string, error) {
			p := filepath.Join(filepath.Dir(r), "unsafe-parent")
			if err := os.Mkdir(p, 0700); err != nil {
				return r, err
			}
			dst := filepath.Join(p, "candidate")
			if err := os.Rename(r, dst); err != nil {
				return r, err
			}
			return dst, os.Chmod(p, 0777)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, i, r := makeCandidate(t)
			path, err := tc.change(c, r)
			if err != nil {
				t.Fatal(err)
			}
			v, err := VerifyCandidateStructure(&c, i, path)
			if err == nil || v.StructureAndBytesMatch {
				t.Fatal("owner-control boundary accepted")
			}
		})
	}
}

func TestIndependentFinalSnapshotDetectsRestoredMtimeAndNestedMutation(t *testing.T) {
	c, _, r := makeCandidate(t)
	root, err := os.OpenRoot(r)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	before, err := fullInventory(root, &c)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(r, c.Assets[0].Filename)
	a, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	raw[0] ^= 1
	if err = os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(p, a.ModTime(), a.ModTime()); err != nil {
		t.Fatal(err)
	}
	after, err := fullInventory(root, &c)
	if err != nil {
		t.Fatal(err)
	}
	if sameInventory(before, after) {
		t.Fatal("restored mtime concealed a changed candidate file")
	}
	if err = os.WriteFile(filepath.Join(r, c.Assets[0].Target, "unknown-after-read"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = fullInventory(root, &c); err == nil {
		t.Fatal("nested changed inventory accepted")
	}
}
