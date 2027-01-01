//go:build linux

package torifts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOrdinaryImageReviewDescriptorRoundTrip(t *testing.T) {
	ctx := context.Background()
	p := newOrdinaryRoot(t)
	l := reviewLease(t, p)
	r := initializeFreshOrdinaryImageReview(ctx, l, nil)
	if !r.Initialized || !r.SyncCompleted || r.ReadyForApp || r.Reason != OrdinaryReviewGeneration {
		t.Fatalf("unexpected review result %+v", r)
	}
	b, err := os.ReadFile(filepath.Join(p, DBFile))
	if err != nil || len(b) == 0 || len(b) > maxOrdinaryReviewImage || sha256.Sum256(b) != r.ImageSHA256 {
		t.Fatalf("invalid image len=%d err=%v", len(b), err)
	}
	if !verifyOrdinaryReviewImage(ctx, b) {
		t.Fatal("exact schema, markers or empty FTS not retained")
	}
	if entries, err := os.ReadDir(p); err != nil || len(entries) != 1 || entries[0].Name() != DBFile {
		t.Fatalf("unexpected children %v %v", entries, err)
	}
	if s, e := os.Stat(filepath.Join(p, DBFile)); e != nil || s.Mode() != 0600 {
		t.Fatalf("wrong file mode: %v %v", s, e)
	}
	e := reviewEvidence(p)
	e.ExclusiveAccess, e.CrossLanguageGatesVerified = true, true
	if d := Inspect(ctx, e); d.Action != Unavailable {
		t.Fatalf("incomplete image promoted: %+v", d)
	}
	if again := initializeFreshOrdinaryImageReview(ctx, l, nil); again.Initialized || again.ReadyForApp {
		t.Fatalf("used lease replay %+v", again)
	}
}

func TestOrdinaryImageReviewEarlyBoundaryDeniesNoMutation(t *testing.T) {
	for _, stage := range []string{"before-image-root-open", "before-image-exclusive-create"} {
		t.Run(stage, func(t *testing.T) {
			p := newOrdinaryRoot(t)
			l := reviewLease(t, p)
			moved := p + "-held"
			r := initializeFreshOrdinaryImageReview(context.Background(), l, func(at string) error {
				if at != stage {
					return nil
				}
				if err := os.Rename(p, moved); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(p, 0700); err != nil {
					t.Fatal(err)
				}
				return nil
			})
			if r.Initialized || r.SyncCompleted || r.ReadyForApp {
				t.Fatalf("replacement accepted %+v", r)
			}
			for _, name := range []string{p, moved} {
				if entries, err := os.ReadDir(name); err != nil || len(entries) != 0 {
					t.Fatalf("root changed %s %v %v", name, entries, err)
				}
			}
		})
	}
}

func TestOrdinaryImageReviewNeverReopensReplacementForWrite(t *testing.T) {
	for _, stage := range []string{"after-image-exclusive-create", "after-image-first-chunk", "after-image-sync"} {
		t.Run(stage, func(t *testing.T) {
			p := newOrdinaryRoot(t)
			l := reviewLease(t, p)
			moved := p + "-held"
			sentinel := []byte("unrelated synthetic bytes")
			swapped := false
			r := initializeFreshOrdinaryImageReview(context.Background(), l, func(at string) error {
				if at != stage {
					return nil
				}
				if err := os.Rename(p, moved); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(p, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(p, DBFile), sentinel, 0600); err != nil {
					t.Fatal(err)
				}
				swapped = true
				return nil
			})
			if !swapped || r.Initialized || r.ReadyForApp || r.ImageSHA256 != [32]byte{} || r.SyncCompleted != (stage == "after-image-sync") {
				t.Fatalf("replacement result %+v seam=%v", r, swapped)
			}
			b, err := os.ReadFile(filepath.Join(p, DBFile))
			if err != nil || !bytes.Equal(b, sentinel) {
				t.Fatalf("replacement mutated %q %v", b, err)
			}
			if s, err := os.Stat(filepath.Join(moved, DBFile)); err != nil || !s.Mode().IsRegular() {
				t.Fatalf("failed placeholder was removed: %v %v", s, err)
			}
		})
	}
}

func TestOrdinaryImageReviewFailureAndExistingRefusal(t *testing.T) {
	for _, at := range []string{"before-image-root-open", "after-image-exclusive-create", "after-image-first-chunk", "after-image-sync", "after-image-readback"} {
		t.Run(at, func(t *testing.T) {
			p := newOrdinaryRoot(t)
			l := reviewLease(t, p)
			r := initializeFreshOrdinaryImageReview(context.Background(), l, func(stage string) error {
				if stage == at {
					return errors.New("synthetic failure")
				}
				return nil
			})
			// Sync completion is historical call evidence, not verified
			// image readiness. Failed post-sync observations still deny.
			wantSync := at == "after-image-sync" || at == "after-image-readback"
			if r.Initialized || r.ReadyForApp || r.ImageSHA256 != [32]byte{} || r.SyncCompleted != wantSync {
				t.Fatalf("failed image accepted or sync mislabeled %+v", r)
			}
			entries, err := os.ReadDir(p)
			if err != nil || at == "before-image-root-open" && len(entries) != 0 || at != "before-image-root-open" && len(entries) != 1 {
				t.Fatalf("wrong failure preservation %v %v", entries, err)
			}
			if again := initializeFreshOrdinaryImageReview(context.Background(), l, nil); again.Initialized || again.ReadyForApp {
				t.Fatalf("failed lease reused %+v", again)
			}
		})
	}
	p := newOrdinaryRoot(t)
	sentinel := []byte("original synthetic fixture")
	path := filepath.Join(p, DBFile)
	if err := os.WriteFile(path, sentinel, 0600); err != nil {
		t.Fatal(err)
	}
	if l, err := AcquireFreshOrdinaryReviewLease(context.Background(), reviewEvidence(p)); err == nil || l != nil {
		t.Fatalf("existing root acquired")
	}
	if r := initializeFreshOrdinaryImageReview(context.Background(), nil, nil); r.Initialized || r.ReadyForApp {
		t.Fatalf("nil lease accepted")
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, sentinel) {
		t.Fatalf("old fixture changed")
	}
}

func TestOrdinaryImageReviewFinalDescriptorBytesRechecked(t *testing.T) {
	p := newOrdinaryRoot(t)
	l := reviewLease(t, p)
	mutated := false
	r := initializeFreshOrdinaryImageReview(context.Background(), l, func(stage string) error {
		if stage != "after-image-readback" {
			return nil
		}
		// Synthetic same-inode write after the first semantic verification:
		// the final descriptor comparison must still deny the result.
		f, err := os.OpenFile(filepath.Join(p, DBFile), os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.WriteAt([]byte{0}, 0); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		mutated = true
		return nil
	})
	if !mutated || r.Initialized || r.ReadyForApp || !r.SyncCompleted || r.ImageSHA256 != [32]byte{} {
		t.Fatalf("late descriptor change falsely accepted or sync overclaimed %+v", r)
	}
	b, err := os.ReadFile(filepath.Join(p, DBFile))
	if err != nil || len(b) == 0 || b[0] != 0 {
		t.Fatalf("failed artifact unexpectedly removed or repaired %v", err)
	}
}

func TestOrdinaryReviewImageHeaderBounds(t *testing.T) {
	b, ok := createOrdinaryReviewImage(context.Background())
	if !ok || !reviewImageHeader(b) {
		t.Fatal("valid synthetic schema image refused")
	}
	for _, tc := range []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{"short", func(v []byte) []byte { return v[:511] }},
		{"oversize", func(v []byte) []byte { return make([]byte, maxOrdinaryReviewImage+1) }},
		{"magic", func(v []byte) []byte { v[0] = 0; return v }},
		{"wal-header", func(v []byte) []byte { v[18] = 2; return v }},
		{"bad-page-size", func(v []byte) []byte { v[16] = 0; v[17] = 3; return v }},
		{"bad-page-count", func(v []byte) []byte { clear(v[28:32]); return v }},
		{"torn-size", func(v []byte) []byte { return v[:len(v)-1] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if reviewImageHeader(tc.mutate(bytes.Clone(b))) {
				t.Fatal("bad geometry accepted")
			}
		})
	}
}

func TestOrdinaryImageReviewCancellationBeforeCreate(t *testing.T) {
	p := newOrdinaryRoot(t)
	l := reviewLease(t, p)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := initializeFreshOrdinaryImageReview(ctx, l, func(stage string) error {
		if stage == "before-image-exclusive-create" {
			cancel()
		}
		return nil
	})
	if r.Initialized || r.SyncCompleted || r.ReadyForApp {
		t.Fatalf("cancelled review accepted %+v", r)
	}
	if e, err := os.ReadDir(p); err != nil || len(e) != 0 {
		t.Fatalf("cancelled review mutated root %v %v", e, err)
	}
}
