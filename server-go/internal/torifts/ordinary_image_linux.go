//go:build linux

package torifts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"sync"

	"github.com/ncruces/go-sqlite3"
	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
	"github.com/ncruces/go-sqlite3/ext/serdes"
)

const maxOrdinaryReviewImage = 16 << 20
const reviewImageChunk = 64 << 10

// No app API or runtime caller. The in-memory transaction/serialized bytes
// are not an on-disk SQLite transaction, crash-atomic publication, migration
// or a populated writer solution. A failed/partial root always stays refused.
type ordinaryImageReviewResult struct {
	Initialized   bool
	SyncCompleted bool // file and directory Sync calls returned success; not image durability or crash-atomicity
	ReadyForApp   bool // always false
	Reason        string
	ImageSHA256   [32]byte
}

// The vendored serdes API uses a package-global one-entry slice VFS queue.
// This narrow review path uses one operation at a time; no arbitrary source
// DB, SQL, path, VFS selection or image bytes cross an exported boundary.
var reviewImageSerdesMu sync.Mutex

func imageReviewMemoryConn(ctx context.Context) (*sql.DB, *sql.Conn, bool) {
	db, err := ncdriver.Open(":memory:", fts5.Register)
	if err != nil {
		return nil, nil, false
	}
	db.SetMaxOpenConns(1)
	c, err := db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		return nil, nil, false
	}
	var journal string
	var fk int
	_, fkErr := c.ExecContext(ctx, "PRAGMA foreign_keys=ON")
	if fkErr != nil || !reviewMemoryTemp(ctx, c) ||
		c.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journal) != nil || journal != "memory" ||
		c.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk) != nil || fk != 1 {
		_ = c.Close()
		_ = db.Close()
		return nil, nil, false
	}
	return db, c, true
}

func reviewRawConn(c *sql.Conn, fn func(*sqlite3.Conn) error) error {
	return c.Raw(func(dc any) error {
		raw, ok := dc.(interface{ Raw() *sqlite3.Conn })
		if !ok || raw.Raw() == nil {
			return errors.New("Tori review raw driver unavailable")
		}
		return fn(raw.Raw())
	})
}

func reviewImageHeader(image []byte) bool {
	if len(image) < 512 || len(image) > maxOrdinaryReviewImage || string(image[:16]) != "SQLite format 3\x00" || image[18] != 1 || image[19] != 1 {
		return false
	}
	size := uint64(binary.BigEndian.Uint16(image[16:18]))
	if size == 1 {
		size = 65536
	}
	pages := uint64(binary.BigEndian.Uint32(image[28:32]))
	return size >= 512 && size <= 65536 && size&(size-1) == 0 && pages != 0 && pages*size == uint64(len(image))
}

func createOrdinaryReviewImage(ctx context.Context) (image []byte, ok bool) {
	if ctx == nil || ctx.Err() != nil {
		return nil, false
	}
	db, c, ok := imageReviewMemoryConn(ctx)
	if !ok {
		return nil, false
	}
	defer func() {
		if e := c.Close(); e != nil {
			ok = false
		}
		if e := db.Close(); e != nil {
			ok = false
		}
		if !ok {
			image = nil
		}
	}()
	tx, err := c.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return nil, false
	}
	defer tx.Rollback()
	var count int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(&count); err != nil || count != 0 ||
		!applyOrdinary80(ctx, tx) || !applyReviewMarkersAndFTS(ctx, tx) || !observeOrdinaryReview(ctx, tx) || tx.Commit() != nil {
		return nil, false
	}
	var pageSize, pageCount uint64
	if c.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize) != nil || c.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pageCount) != nil ||
		pageSize < 512 || pageSize > 65536 || pageCount == 0 || pageCount > maxOrdinaryReviewImage/pageSize {
		return nil, false
	}
	// Exact closed-data image from fixed reviewed DDL, no user or mutable disk data.
	reviewImageSerdesMu.Lock()
	err = reviewRawConn(c, func(raw *sqlite3.Conn) error {
		image, err = serdes.Serialize(raw, "main")
		return err
	})
	reviewImageSerdesMu.Unlock()
	ok = err == nil && ctx.Err() == nil && uint64(len(image)) == pageSize*pageCount && reviewImageHeader(image)
	return image, ok
}

func verifyOrdinaryReviewImage(ctx context.Context, image []byte) (ok bool) {
	if ctx == nil || ctx.Err() != nil || !reviewImageHeader(image) {
		return false
	}
	db, c, ok := imageReviewMemoryConn(ctx)
	if !ok {
		return false
	}
	defer func() {
		if e := c.Close(); e != nil {
			ok = false
		}
		if e := db.Close(); e != nil {
			ok = false
		}
	}()
	// Caller only uses the exact known emitted image or exact byte-for-byte
	// descriptor readback. Deserialize targets a new in-memory database only.
	reviewImageSerdesMu.Lock()
	err := reviewRawConn(c, func(raw *sqlite3.Conn) error { return serdes.Deserialize(raw, "main", image) })
	reviewImageSerdesMu.Unlock()
	if err != nil || ctx.Err() != nil {
		return false
	}
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return false
	}
	verified := observeOrdinaryReview(ctx, tx)
	return verified && tx.Rollback() == nil
}

func reviewImageEntryStable(l *FreshOrdinaryLease, root *os.Root, file *os.File, initial os.FileInfo, size int64) bool {
	if !l.stableLocked() || root == nil || file == nil || initial == nil {
		return false
	}
	r, err := root.Stat(".")
	native, fe := file.Stat()
	named, ne := root.Lstat(DBFile)
	if err != nil || fe != nil || ne != nil || !os.SameFile(l.rootInfo, r) || !os.SameFile(initial, native) || !os.SameFile(native, named) ||
		!privateOrdinaryFile(native) || !privateOrdinaryFile(named) || native.Size() != size || named.Size() != size {
		return false
	}
	// Bounded descriptor-relative enumeration, not a pathname SQLite open.
	d, err := root.Open(".")
	if err != nil {
		return false
	}
	defer d.Close()
	actualRoot, err := d.Stat()
	if err != nil || !os.SameFile(l.rootInfo, actualRoot) {
		return false
	}
	entries, err := d.ReadDir(2)
	if err != nil && !errors.Is(err, io.EOF) || len(entries) != 1 || entries[0].Name() != DBFile {
		return false
	}
	more, err := d.ReadDir(1)
	return len(more) == 0 && errors.Is(err, io.EOF) && l.stableLocked()
}

// Linux-only private review experiment. Never opens a path in SQLite. All
// SQLite work is in memory; exactly one O_EXCL-created descriptor receives
// bounded image bytes and remains held throughout sync/readback. The lease
// is consumed even on failure. No sidecar creation, rollback journal unlink,
// rename, chmod, truncation, cleanup or user path/database read is attempted.
func initializeFreshOrdinaryImageReview(ctx context.Context, l *FreshOrdinaryLease, fault func(string) error) (result ordinaryImageReviewResult) {
	result.Reason = "review-image-unavailable"
	if l == nil || l.ordinaryLeaseState == nil || ctx == nil {
		return result
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.used || l.closed || !l.freshLocked(ctx) {
		return result
	}
	l.used = true
	step := func(name string) bool {
		return ctx.Err() == nil && (fault == nil || fault(name) == nil) && ctx.Err() == nil
	}
	image, ok := createOrdinaryReviewImage(ctx)
	if !ok || !verifyOrdinaryReviewImage(ctx, image) || !step("before-image-root-open") || !l.freshLocked(ctx) {
		return result
	}
	root, err := os.OpenRoot(l.rootPath)
	if err != nil {
		return result
	}
	defer root.Close()
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(l.rootInfo, actual) || !step("before-image-exclusive-create") || !l.freshLocked(ctx) {
		return result
	}
	file, err := root.OpenFile(DBFile, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return result
	}
	defer func() {
		if file.Close() != nil {
			result.Initialized, result.ReadyForApp = false, false
			result.Reason = "image-close-unverified"
		}
	}()
	initial, err := file.Stat()
	if err != nil || !reviewImageEntryStable(l, root, file, initial, 0) || !step("after-image-exclusive-create") {
		return result
	}
	for off := 0; off < len(image); {
		if ctx.Err() != nil || !reviewImageEntryStable(l, root, file, initial, int64(off)) {
			return result
		}
		end := min(off+reviewImageChunk, len(image))
		n, e := file.WriteAt(image[off:end], int64(off))
		if e != nil || n != end-off {
			return result
		}
		first := off == 0
		off = end
		if first && !step("after-image-first-chunk") {
			return result
		}
	}
	if !reviewImageEntryStable(l, root, file, initial, int64(len(image))) || file.Sync() != nil || l.file.Sync() != nil ||
		!reviewImageEntryStable(l, root, file, initial, int64(len(image))) {
		return result
	}
	result.SyncCompleted = true
	if !step("after-image-sync") || !reviewImageEntryStable(l, root, file, initial, int64(len(image))) {
		return result
	}
	// Read exactly the emitted length from the SAME descriptor, not a named
	// path or an arbitrary replacement DB, and verify every byte and schema.
	back := make([]byte, len(image))
	if n, e := file.ReadAt(back, 0); n != len(back) || e != nil {
		return result
	}
	if !bytes.Equal(image, back) || !verifyOrdinaryReviewImage(ctx, back) || !step("after-image-readback") ||
		!reviewImageEntryStable(l, root, file, initial, int64(len(image))) {
		return result
	}
	// Final descriptor byte recheck after verification; not a claim of defense
	// against writers that can interfere after this observation (no app handoff).
	if n, e := file.ReadAt(back, 0); n != len(back) || e != nil || !bytes.Equal(image, back) || ctx.Err() != nil {
		return result
	}
	if !reviewImageEntryStable(l, root, file, initial, int64(len(image))) {
		return result
	}
	result.Initialized = true
	result.Reason = OrdinaryReviewGeneration
	result.ImageSHA256 = sha256.Sum256(back)
	return result
}
