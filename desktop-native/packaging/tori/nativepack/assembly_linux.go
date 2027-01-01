//go:build linux

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"

	"github.com/yetone/alma/desktop-native/packaging/tori/payloadverify"
)

func canonicalExisting(p string) bool {
	if !filepath.IsAbs(p) || filepath.Clean(p) != p || p == "/" || strings.HasPrefix(p, "//") {
		return false
	}
	real, err := filepath.EvalSymlinks(p)
	return err == nil && real == p
}
func overlaps(a, b string) bool {
	inside := func(parent, child string) bool {
		r, e := filepath.Rel(parent, child)
		return e == nil && r != ".." && !strings.HasPrefix(r, "../")
	}
	return inside(a, b) || inside(b, a)
}
func privateDir(i os.FileInfo) bool {
	if i == nil {
		return false
	}
	s, ok := i.Sys().(*syscall.Stat_t)
	return ok && s.Uid == uint32(os.Geteuid()) && i.Mode() == os.ModeDir|0700
}
func privateRow(i os.FileInfo, row payloadverify.FileEvidence) bool {
	if i == nil {
		return false
	}
	s, ok := i.Sys().(*syscall.Stat_t)
	return ok && s.Uid == uint32(os.Geteuid()) && s.Nlink == 1 && i.Mode() == 0600 && i.Size() == row.Size
}
func sameStat(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return false
	}
	x, ok := a.Sys().(*syscall.Stat_t)
	y, ok2 := b.Sys().(*syscall.Stat_t)
	return ok && ok2 && x.Dev == y.Dev && x.Ino == y.Ino && x.Nlink == y.Nlink && x.Uid == y.Uid && x.Mode == y.Mode && x.Size == y.Size && x.Mtim == y.Mtim && x.Ctim == y.Ctim
}
func copyLeaf(source, output *os.Root, row payloadverify.FileEvidence) error {
	before, e := source.Lstat(row.Path)
	if e != nil || !privateRow(before, row) {
		return errors.New("source leaf changed before copy")
	}
	f, e := source.OpenFile(row.Path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return errors.New("source leaf unavailable")
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !sameStat(before, opened) {
		return errors.New("source leaf changed on open")
	}
	if e := output.MkdirAll(path.Dir(row.Path), 0700); e != nil {
		return errors.New("private output directory unavailable")
	}
	g, e := output.OpenFile(row.Path, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return errors.New("exclusive private output leaf creation failed")
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(g, h), io.LimitReader(f, row.Size+1))
	syncErr := g.Sync()
	closeErr := g.Close()
	after, e1 := f.Stat()
	current, e2 := source.Lstat(row.Path)
	if copyErr != nil || syncErr != nil || closeErr != nil || e1 != nil || e2 != nil || n != row.Size || hex.EncodeToString(h.Sum(nil)) != row.SHA256 || !sameStat(before, after) || !sameStat(before, current) {
		return errors.New("copy/source hash or identity changed; private incomplete output is quarantined")
	}
	return nil
}

// assembleInert is an unhooked prerequisite, exercised only on synthetic
// fixtures. It copies a reverified exact *partial* inventory into a fresh
// private payload directory. It never marks an executable, assembles a native
// package, signs, changes existing paths, or performs cleanup. Production
// build must never use partial inputs. Stable owner-controlled Linux parents
// only; native signed-app mode/xattr preservation is a separate review.
func assembleInert(q payloadverify.Request, version, parent string) (payloadverify.Report, error) {
	var none payloadverify.Report
	if !canonicalExisting(parent) {
		return none, errors.New("assembly parent must be canonical existing private scratch")
	}
	for _, p := range []string{q.PayloadRoot, q.BackendReceiptPath, q.NativeEvidencePath} {
		if overlaps(parent, p) {
			return none, errors.New("assembly parent overlaps input")
		}
	}
	parentInfo, e := os.Lstat(parent)
	if e != nil || !privateDir(parentInfo) {
		return none, errors.New("assembly parent must be owner-private")
	}
	out, e := os.OpenRoot(parent)
	if e != nil {
		return none, e
	}
	defer out.Close()
	opened, e := out.Lstat(".")
	if e != nil || !sameStat(parentInfo, opened) {
		return none, errors.New("assembly parent changed on open")
	}
	if _, e = out.Lstat("payload"); !errors.Is(e, os.ErrNotExist) {
		return none, errors.New("assembly destination already exists or is inaccessible")
	}
	initial, e := payloadverify.Verify(q)
	if e != nil {
		return none, e
	}
	p, e := planVerified(q, initial, version)
	if e != nil {
		return none, e
	}
	src, e := os.OpenRoot(q.PayloadRoot)
	if e != nil {
		return none, e
	}
	defer src.Close()
	sourceRoot, e := src.Lstat(".")
	if e != nil || !privateDir(sourceRoot) {
		return none, errors.New("source root changed")
	}
	current, e := os.Lstat(q.PayloadRoot)
	if e != nil || !sameStat(sourceRoot, current) || !canonicalExisting(q.PayloadRoot) {
		return none, errors.New("source root changed before copy")
	}
	if e = out.Mkdir("payload", 0700); e != nil {
		return none, errors.New("exclusive payload root creation failed")
	}
	dst, e := out.OpenRoot("payload")
	if e != nil {
		return none, e
	}
	defer dst.Close()
	for _, row := range p.Files {
		if e = copyLeaf(src, dst, row); e != nil {
			return none, e
		}
	}
	// Copy receipts stay outside the destination and are independently pinned.
	// Re-run the exact verifier on both original and copied inventory.
	original, e := payloadverify.Verify(q)
	if e != nil || !reflect.DeepEqual(original, initial) {
		return none, errors.New("original payload changed; copied payload remains quarantined")
	}
	copied := q
	copied.PayloadRoot = filepath.Join(parent, "payload")
	observed, e := payloadverify.Verify(copied)
	if e != nil || !reflect.DeepEqual(observed, initial) {
		return none, errors.New("copy verification failed; output remains quarantined")
	}
	end, e := os.Lstat(parent)
	currentParent, e2 := out.Lstat(".")
	if e != nil || e2 != nil || !canonicalExisting(parent) || !os.SameFile(parentInfo, end) || !os.SameFile(parentInfo, currentParent) || !privateDir(end) || !privateDir(currentParent) {
		return none, errors.New("assembly parent changed; output remains quarantined")
	}
	endSource, e := src.Lstat(".")
	pathSource, e2 := os.Lstat(q.PayloadRoot)
	if e != nil || e2 != nil || !sameStat(sourceRoot, endSource) || !sameStat(sourceRoot, pathSource) {
		return none, errors.New("source directory changed; output remains quarantined")
	}
	return observed, nil
}
