//go:build linux && amd64

package torifts

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Exact prior independently verified official Linux x64 Node v24.24.0
// executable. No ambient PATH or arbitrary binary fallback.
//
//go:embed testdata/ordinary_image_node_probe.mjs
var ordinaryImageNodeProbe string

func TestOrdinaryImageReviewNodeDetached(t *testing.T) {
	node := os.Getenv("TORI_TEST_NODE")
	if node == "" {
		t.Skip("optional explicitly selected exact verified Node synthetic fixture")
	}
	if !filepath.IsAbs(node) || filepath.Clean(node) != node {
		t.Fatal("explicit canonical Node path required")
	}
	canonical, e := filepath.EvalSymlinks(node)
	if e != nil || canonical != node {
		t.Fatal("Node path not exact")
	}
	f, e := os.Open(node)
	if e != nil {
		t.Fatal(e)
	}
	st, e := f.Stat()
	h := sha256.New()
	var n int64
	if e == nil && st.Mode().IsRegular() && st.Size() > 0 && st.Size() <= 256<<20 {
		n, e = io.Copy(h, io.LimitReader(f, (256<<20)+1))
	}
	ce := f.Close()
	if e != nil || ce != nil || st == nil || n != st.Size() || hex.EncodeToString(h.Sum(nil)) != "33a44002e9325102d5c6b62ded489d780fa5de598991538bc3c83187718ce48f" {
		t.Fatal("exact verified Node executable digest required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p := newOrdinaryRoot(t)
	lease := reviewLease(t, p)
	r := initializeFreshOrdinaryImageReview(ctx, lease, nil)
	if !r.Initialized || !r.SyncCompleted || r.ReadyForApp {
		t.Fatalf("review image unavailable %+v", r)
	}
	// Only this test's freshly emitted synthetic fixture is read.
	image, e := os.ReadFile(filepath.Join(p, DBFile))
	if e != nil || len(image) > maxOrdinaryReviewImage || sha256.Sum256(image) != r.ImageSHA256 {
		t.Fatal("fixture bytes unexpected")
	}
	data, e := json.Marshal(struct {
		Image      []byte                    `json:"image"`
		SHA        string                    `json:"sha256"`
		Statements []OrdinaryReviewStatement `json:"statements"`
	}{image, hex.EncodeToString(r.ImageSHA256[:]), FreshOrdinaryReviewStatements()})
	if e != nil {
		t.Fatal(e)
	}
	// Explicit test-only Node command; no cwd/home/PATH inheritance, no
	// application or package import; probe uses only Node built-in SQLite.
	dir := t.TempDir()
	cmd := exec.CommandContext(ctx, node, "--input-type=module", "-e", ordinaryImageNodeProbe)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "PATH="}
	cmd.Stdin = bytes.NewReader(data)
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("detached Node review failed %v\n%s", e, out)
	}
	t.Logf("exact review receipt: %s", out)
}
