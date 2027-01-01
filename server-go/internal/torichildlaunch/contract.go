// Package torichildlaunch validates review-only Node file identities and health
// correlation. It never starts a process, grants stage authorization, reads
// ambient environment or consults PATH. A complete separately reviewed stage,
// immutable private ownership and child process lifecycle proof remain required.
package torichildlaunch

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var errContract = errors.New("Tori child stage review evidence denied")
var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})(-dev)?$`)

const manifestLimit int64 = 16 * 1024

// Expected values come from independently reviewed evidence, never the
// candidate manifest itself, environment variables or a user-chosen PATH.
type Expected struct{ ContractSHA256, BackendManifestSHA256, SourceCommit, Target, Version string }

// ReviewTargets reports bound absolute paths only. LaunchAuthorized always
// false: this contract references an INCOMPLETE Go-only backend manifest.
type ReviewTargets struct {
	Node, Script, Target, SourceCommit string
	LaunchAuthorized                   bool
}
type artifact struct {
	role, path, digest string
	size               int64
}

func validVersion(v string) bool {
	if !versionPattern.MatchString(v) {
		return false
	}
	nonzero := false
	for _, part := range strings.Split(strings.TrimSuffix(v, "-dev"), ".") {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return false
		}
		nonzero = nonzero || n > 0
	}
	return nonzero
}
func validTarget(t string) bool {
	switch t {
	case "linux-x64", "linux-arm64", "macos-x86_64", "macos-arm64", "windows-x64", "windows-arm64":
		return true
	}
	return false
}
func Validate(stage string, e Expected) (ReviewTargets, error) {
	denied := func() (ReviewTargets, error) { return ReviewTargets{}, errContract }
	if !digestPattern.MatchString(e.ContractSHA256) || !digestPattern.MatchString(e.BackendManifestSHA256) || !commitPattern.MatchString(e.SourceCommit) || !validVersion(e.Version) || !validTarget(e.Target) {
		return denied()
	}
	before, ok := directory(stage)
	if !ok {
		return denied()
	}
	root, err := os.OpenRoot(stage)
	if err != nil {
		return denied()
	}
	defer root.Close()
	actual, err := root.Stat(".")
	if err != nil || !sameInfo(before, actual) {
		return denied()
	}
	c, err := verified(root, stage, "node-launch-evidence.json", manifestLimit, 0, e.ContractSHA256, false, true)
	if err != nil {
		return denied()
	}
	b, err := verified(root, stage, "backend-manifest.json", manifestLimit, 0, e.BackendManifestSHA256, false, true)
	if err != nil {
		return denied()
	}
	m, err := exactObject(c, "schema_version", "kind", "status", "release_ready", "source_commit", "target", "version", "backend_manifest_sha256", "files")
	if err != nil || !literal(m, "schema_version", "1") || !stringIs(m, "kind", "tori-node-launch-evidence") || !stringIs(m, "status", "review-only") || !literal(m, "release_ready", "false") || !stringIs(m, "source_commit", e.SourceCommit) || !stringIs(m, "target", e.Target) || !stringIs(m, "version", e.Version) || !stringIs(m, "backend_manifest_sha256", e.BackendManifestSHA256) {
		return denied()
	}
	old, err := exactObject(b, "schema_version", "status", "release_ready", "target", "version", "source_commit", "files", "missing")
	if err != nil || !literal(old, "schema_version", "1") || !stringIs(old, "status", "incomplete") || !literal(old, "release_ready", "false") || !stringIs(old, "source_commit", e.SourceCommit) || !stringIs(old, "target", e.Target) || !stringIs(old, "version", e.Version) {
		return denied()
	}
	var missing []string
	if json.Unmarshal(old["missing"], &missing) != nil || !slices.Equal(missing, []string{"node-runtime", "node-server", "node-workers", "native-dependencies"}) {
		return denied()
	}
	goRel, nodeRel := "bin/tori-server", "bin/node"
	if strings.HasPrefix(e.Target, "windows-") {
		goRel += ".exe"
		nodeRel += ".exe"
	}
	scriptRel := "lib/server.mjs"
	// Match exact roles and paths in order; no caller-selected names, aliases,
	// traversal, current-directory fallback or extra duplicate roles.
	currentGo, err := artifacts(old["files"], []string{"go-backend"}, []string{goRel})
	if err != nil {
		return denied()
	}
	node, err := artifacts(m["files"], []string{"node-runtime", "node-server"}, []string{nodeRel, scriptRel})
	if err != nil {
		return denied()
	}
	if _, err = verified(root, stage, goRel, 256*1024*1024, currentGo[0].size, currentGo[0].digest, true, false); err != nil {
		return denied()
	}
	if _, err = verified(root, stage, nodeRel, 256*1024*1024, node[0].size, node[0].digest, true, false); err != nil {
		return denied()
	}
	if _, err = verified(root, stage, scriptRel, 64*1024*1024, node[1].size, node[1].digest, false, false); err != nil {
		return denied()
	}
	after, ok := directory(stage)
	if !ok || !sameInfo(before, after) {
		return denied()
	}
	return ReviewTargets{Node: filepath.Join(stage, filepath.FromSlash(nodeRel)), Script: filepath.Join(stage, filepath.FromSlash(scriptRel)), Target: e.Target, SourceCommit: e.SourceCommit, LaunchAuthorized: false}, nil
}
func artifacts(raw json.RawMessage, roles, paths []string) ([]artifact, error) {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil || len(list) != len(roles) {
		return nil, errContract
	}
	out := make([]artifact, 0, len(list))
	for i, item := range list {
		m, err := exactObject(item, "role", "path", "sha256", "size")
		if err != nil || !stringIs(m, "role", roles[i]) || !stringIs(m, "path", paths[i]) {
			return nil, errContract
		}
		var digest string
		var size int64
		if json.Unmarshal(m["sha256"], &digest) != nil || !digestPattern.MatchString(digest) || json.Unmarshal(m["size"], &size) != nil || size <= 0 {
			return nil, errContract
		}
		out = append(out, artifact{roles[i], paths[i], digest, size})
	}
	return out, nil
}
func exactObject(b []byte, keys ...string) (map[string]json.RawMessage, error) {
	m, err := jsonObject(b)
	if err != nil || len(m) != len(keys) {
		return nil, errContract
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return nil, errContract
		}
	}
	return m, nil
}
func jsonObject(b []byte) (map[string]json.RawMessage, error) {
	// encoding/json may replace malformed UTF-8 during decoding. These
	// exact evidence and health objects must be valid UTF-8 on the wire.
	if !utf8.Valid(b) {
		return nil, errContract
	}
	d := json.NewDecoder(bytes.NewReader(b))
	t, err := d.Token()
	if err != nil || t != json.Delim('{') {
		return nil, errContract
	}
	m := map[string]json.RawMessage{}
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return nil, errContract
		}
		s, ok := k.(string)
		if !ok {
			return nil, errContract
		}
		if _, dup := m[s]; dup {
			return nil, errContract
		}
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return nil, errContract
		}
		m[s] = value
	}
	t, err = d.Token()
	if err != nil || t != json.Delim('}') {
		return nil, errContract
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, errContract
	}
	return m, nil
}
func stringIs(m map[string]json.RawMessage, k, want string) bool {
	var s string
	return json.Unmarshal(m[k], &s) == nil && s == want
}
func literal(m map[string]json.RawMessage, k, want string) bool {
	return strings.TrimSpace(string(m[k])) == want
}
func modeSafe(m os.FileMode) bool {
	return m&(os.ModeSymlink|os.ModeSetuid|os.ModeSetgid|os.ModeSticky) == 0 && (runtime.GOOS == "windows" || m.Perm()&0022 == 0)
}
func directory(path string) (os.FileInfo, bool) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.HasPrefix(path, "\\\\") || strings.HasPrefix(path, "//") {
		return nil, false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || !modeSafe(info.Mode()) {
		return nil, false
	}
	actual, err := filepath.EvalSymlinks(path)
	return info, err == nil && actual == path
}
func sameInfo(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Mode() == b.Mode() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}
func verified(root *os.Root, stage, rel string, limit, size int64, expected string, executable, read bool) ([]byte, error) {
	if !digestPattern.MatchString(expected) {
		return nil, errContract
	}
	parts := strings.Split(rel, "/")
	for i := 1; i < len(parts); i++ {
		p := strings.Join(parts[:i], "/")
		info, err := root.Lstat(filepath.FromSlash(p))
		if err != nil || !info.IsDir() || !modeSafe(info.Mode()) {
			return nil, errContract
		}
	}
	native := filepath.FromSlash(rel)
	full := filepath.Join(stage, native)
	resolved, err := filepath.EvalSymlinks(full)
	if err != nil || resolved != full {
		return nil, errContract
	}
	before, err := root.Lstat(native)
	if err != nil || !before.Mode().IsRegular() || !modeSafe(before.Mode()) || before.Size() <= 0 || before.Size() > limit || (size != 0 && before.Size() != size) || executable && runtime.GOOS != "windows" && before.Mode().Perm()&0111 == 0 {
		return nil, errContract
	}
	f, err := root.Open(native)
	if err != nil {
		return nil, errContract
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !sameInfo(before, opened) || !singleLink(f) {
		return nil, errContract
	}
	h := sha256.New()
	var buf bytes.Buffer
	var w io.Writer = h
	if read {
		w = io.MultiWriter(h, &buf)
	}
	n, err := io.Copy(w, io.LimitReader(f, limit+1))
	if err != nil || n != before.Size() || hex.EncodeToString(h.Sum(nil)) != expected {
		return nil, errContract
	}
	after, err := f.Stat()
	named, err2 := root.Lstat(native)
	again, err3 := filepath.EvalSymlinks(full)
	if err != nil || err2 != nil || err3 != nil || again != full || !sameInfo(opened, after) || !sameInfo(opened, named) || !singleLink(f) {
		return nil, errContract
	}
	return buf.Bytes(), nil
}
