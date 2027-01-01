// Command backendverify checks a private, Go-only Tori backend stage against
// independently supplied build evidence. It never starts or publishes a stage.
package main

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

const (
	manifestName     = "backend-manifest.json"
	goPackage        = "github.com/yetone/alma/server-go/cmd/alma-server"
	goModule         = "github.com/yetone/alma/server-go"
	maxManifestBytes = 16 * 1024
	maxBinaryBytes   = 256 * 1024 * 1024
)

var (
	commitPattern  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	hashPattern    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})(-dev)?$`)
	missingRoles   = []string{"node-runtime", "node-server", "node-workers", "native-dependencies"}
)

func validVersion(version string) bool {
	if !versionPattern.MatchString(version) {
		return false
	}
	var nonzero bool
	for _, part := range strings.Split(strings.TrimSuffix(version, "-dev"), ".") {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return false
		}
		nonzero = nonzero || n > 0
	}
	return nonzero
}

type stageTarget struct{ goos, goarch, name string }

func lookupTarget(target string) (stageTarget, bool) {
	switch target {
	case "linux-x64":
		return stageTarget{"linux", "amd64", "tori-server"}, true
	case "linux-arm64":
		return stageTarget{"linux", "arm64", "tori-server"}, true
	case "macos-x86_64":
		return stageTarget{"darwin", "amd64", "tori-server"}, true
	case "macos-arm64":
		return stageTarget{"darwin", "arm64", "tori-server"}, true
	case "windows-x64":
		return stageTarget{"windows", "amd64", "tori-server.exe"}, true
	case "windows-arm64":
		return stageTarget{"windows", "arm64", "tori-server.exe"}, true
	}
	return stageTarget{}, false
}

type fileEvidence struct {
	Role   string `json:"role"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}
type manifest struct {
	SchemaVersion int            `json:"schema_version"`
	Status        string         `json:"status"`
	ReleaseReady  *bool          `json:"release_ready"`
	Target        string         `json:"target"`
	Version       string         `json:"version"`
	SourceCommit  string         `json:"source_commit"`
	Files         []fileEvidence `json:"files"`
	Missing       []string       `json:"missing"`
}

type report struct {
	SchemaVersion           int          `json:"schema_version"`
	Status                  string       `json:"status"`
	StageVerified           bool         `json:"stage_verified"`
	ReleaseReady            bool         `json:"release_ready"`
	RuntimeVerified         bool         `json:"runtime_verified"`
	EmbeddedVersionVerified bool         `json:"embedded_version_verified"`
	Target                  string       `json:"target"`
	DeclaredVersion         string       `json:"declared_version"`
	DeclaredSourceCommit    string       `json:"declared_source_commit"`
	GoToolchain             string       `json:"go_toolchain"`
	GoBinary                fileEvidence `json:"go_binary"`
	Missing                 []string     `json:"missing"`
	// These are later release conditions, not passed tests or runtime probes.
	Unverified []string `json:"unverified"`
}

// Strictly reject duplicate JSON keys at any level. Decoder's struct purpose
// alone would otherwise accept later duplicate fields.
func rejectDuplicates(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 8 {
			return errors.New("manifest nesting limit")
		}
		tok, err := d.Token()
		if err != nil {
			return err
		}
		delim, ok := tok.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			keys := map[string]bool{}
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return err
				}
				key, ok := k.(string)
				if !ok {
					return errors.New("invalid manifest key")
				}
				fold := strings.ToLower(key)
				if keys[fold] {
					return errors.New("duplicate manifest key")
				}
				keys[fold] = true
				if err := walk(depth + 1); err != nil {
					return err
				}
			}
		case '[':
			for d.More() {
				if err := walk(depth + 1); err != nil {
					return err
				}
			}
		default:
			return errors.New("invalid JSON delimiter")
		}
		_, err = d.Token()
		return err
	}
	if err := walk(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("trailing manifest data")
	}
	return nil
}

func exactObjectKeys(raw map[string]json.RawMessage, keys ...string) bool {
	if len(raw) != len(keys) {
		return false
	}
	for _, key := range keys {
		if _, ok := raw[key]; !ok {
			return false
		}
	}
	return true
}

func parseManifest(data []byte) (manifest, error) {
	var m manifest
	if err := rejectDuplicates(data); err != nil {
		return m, errors.New("duplicate, malformed, or oversized manifest structure")
	}
	// json struct fields match case-insensitively. Require exact lowercase
	// spellings and all fields in the versioned schema instead.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil || !exactObjectKeys(raw, "schema_version", "status", "release_ready", "target", "version", "source_commit", "files", "missing") {
		return m, errors.New("invalid manifest schema fields")
	}
	var files []map[string]json.RawMessage
	if err := json.Unmarshal(raw["files"], &files); err != nil || len(files) != 1 || !exactObjectKeys(files[0], "role", "path", "sha256", "size") {
		return m, errors.New("invalid Go-only file schema")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, errors.New("manifest schema/type mismatch")
	}
	return m, nil
}

func exactDir(root *os.Root, path string, names ...string) error {
	info, err := root.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("stage directory missing or non-directory")
	}
	f, err := root.Open(path)
	if err != nil {
		return errors.New("stage directory unreadable")
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.IsDir() {
		return errors.New("stage directory changed")
	}
	entries, err := f.ReadDir(len(names) + 1)
	if err != nil && err != io.EOF {
		return errors.New("stage directory unreadable")
	}
	if len(entries) != len(names) {
		return errors.New("unexpected or missing stage entry")
	}
	for _, entry := range entries {
		if !slices.Contains(names, entry.Name()) {
			return errors.New("unexpected stage entry")
		}
	}
	return nil
}

func openRegular(root *os.Root, path string, max int64) (*os.File, os.FileInfo, error) {
	before, err := root.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > max || !singleLink(before) {
		return nil, nil, errors.New("file missing, linked, non-regular, or too large")
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, nil, errors.New("stage file unreadable")
	}
	opened, err := f.Stat()
	if err != nil || !sameSnapshot(before, opened) {
		f.Close()
		return nil, nil, errors.New("stage file changed on open")
	}
	return f, opened, nil
}

func sameSnapshot(before, after os.FileInfo) bool {
	return before != nil && after != nil && os.SameFile(before, after) && after.Mode().IsRegular() && singleLink(after) && before.Size() == after.Size() && before.ModTime() == after.ModTime()
}

func unchanged(root *os.Root, path string, f *os.File, before os.FileInfo) bool {
	opened, e1 := f.Stat()
	current, e2 := root.Lstat(path)
	return e1 == nil && e2 == nil && sameSnapshot(before, opened) && sameSnapshot(before, current)
}

// This validates a single target executable header without executing it. The
// independently supplied digest is matched before the binary parsing.
func verifyFormat(f *os.File, target stageTarget) error {
	good := false
	switch target.goos {
	case "linux":
		x, err := elf.NewFile(f)
		if err == nil {
			defer x.Close()
			machine := elf.EM_X86_64
			if target.goarch == "arm64" {
				machine = elf.EM_AARCH64
			}
			good = x.Class == elf.ELFCLASS64 && x.Data == elf.ELFDATA2LSB && x.Type == elf.ET_EXEC && x.Machine == machine
		}
	case "darwin":
		x, err := macho.NewFile(f)
		if err == nil {
			defer x.Close()
			cpu := macho.CpuAmd64
			if target.goarch == "arm64" {
				cpu = macho.CpuArm64
			}
			good = x.Magic == macho.Magic64 && x.Type == macho.TypeExec && x.Cpu == cpu
		}
	case "windows":
		x, err := pe.NewFile(f)
		if err == nil {
			defer x.Close()
			machine := uint16(pe.IMAGE_FILE_MACHINE_AMD64)
			if target.goarch == "arm64" {
				machine = pe.IMAGE_FILE_MACHINE_ARM64
			}
			_, sixtyFour := x.OptionalHeader.(*pe.OptionalHeader64)
			good = sixtyFour && x.Machine == machine && x.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE != 0 && x.Characteristics&pe.IMAGE_FILE_DLL == 0
		}
	}
	if !good {
		return errors.New("unexpected executable header/architecture")
	}
	return nil
}

func verifyGoInfo(f *os.File, target stageTarget) (string, error) {
	bi, err := buildinfo.Read(f)
	if err != nil || bi.Path != goPackage || bi.Main.Path != goModule || bi.GoVersion == "" {
		return "", errors.New("unexpected Go backend build info")
	}
	settings := map[string]string{}
	for _, s := range bi.Settings {
		if _, exists := settings[s.Key]; exists {
			return "", errors.New("ambiguous Go build settings")
		}
		settings[s.Key] = s.Value
	}
	for k, v := range map[string]string{"GOOS": target.goos, "GOARCH": target.goarch, "CGO_ENABLED": "0", "-buildmode": "exe", "-compiler": "gc", "-trimpath": "true"} {
		if settings[k] != v {
			return "", errors.New("backend build settings mismatch")
		}
	}
	return bi.GoVersion, nil
}

func verify(rootPath, targetName, version, commit, digest string) (report, error) {
	var r report
	target, ok := lookupTarget(targetName)
	if !ok || !validVersion(version) || !commitPattern.MatchString(commit) || !hashPattern.MatchString(digest) {
		return r, errors.New("invalid expected build evidence")
	}
	if !filepath.IsAbs(rootPath) || filepath.Clean(rootPath) != rootPath {
		return r, errors.New("stage root must be an exact absolute path")
	}
	resolved, err := filepath.EvalSymlinks(rootPath)
	if err != nil || resolved != rootPath {
		return r, errors.New("stage root alias or inaccessible root")
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return r, errors.New("stage root unreadable")
	}
	defer root.Close()
	stageInfo, err := root.Lstat(".")
	if err != nil || !privateRoot(stageInfo) {
		return r, errors.New("stage root must be a private owner directory")
	}
	if err := exactDir(root, ".", manifestName, "bin"); err != nil {
		return r, err
	}
	if err := exactDir(root, "bin", target.name); err != nil {
		return r, err
	}
	mf, ms, err := openRegular(root, manifestName, maxManifestBytes)
	if err != nil {
		return r, err
	}
	defer mf.Close()
	data, err := io.ReadAll(io.LimitReader(mf, maxManifestBytes+1))
	if err != nil || int64(len(data)) != ms.Size() || !unchanged(root, manifestName, mf, ms) {
		return r, errors.New("manifest changed or unreadable")
	}
	m, err := parseManifest(data)
	if err != nil {
		return r, err
	}
	if m.SchemaVersion != 1 || m.Status != "incomplete" || m.ReleaseReady == nil || *m.ReleaseReady || m.Target != targetName || m.Version != version || m.SourceCommit != commit || !slices.Equal(m.Missing, missingRoles) || len(m.Files) != 1 {
		return r, errors.New("manifest declares conflicting or completed stage")
	}
	item := m.Files[0]
	path := "bin/" + target.name
	if item.Role != "go-backend" || item.Path != path || item.SHA256 != digest || item.Size < 1 || item.Size > maxBinaryBytes {
		return r, errors.New("unexpected Go component evidence")
	}
	f, stat, err := openRegular(root, filepath.FromSlash(path), maxBinaryBytes)
	if err != nil {
		return r, err
	}
	defer f.Close()
	if stat.Size() != item.Size || (runtime.GOOS != "windows" && stat.Mode().Perm()&0111 == 0) {
		return r, errors.New("Go component size or executable mode differs")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, item.Size+1))
	if err != nil || n != item.Size || hex.EncodeToString(hash.Sum(nil)) != digest {
		return r, errors.New("Go binary digest/size mismatch")
	}
	if err := verifyFormat(f, target); err != nil {
		return r, err
	}
	toolchain, err := verifyGoInfo(f, target)
	if err != nil {
		return r, err
	}
	currentRoot, rootErr := root.Lstat(".")
	if rootErr != nil || !os.SameFile(stageInfo, currentRoot) || !privateRoot(currentRoot) {
		return r, errors.New("stage root changed during verification")
	}
	if !unchanged(root, filepath.FromSlash(path), f, stat) || !unchanged(root, manifestName, mf, ms) {
		return r, errors.New("stage changed during verification")
	}
	if err := exactDir(root, ".", manifestName, "bin"); err != nil {
		return r, err
	}
	if err := exactDir(root, "bin", target.name); err != nil {
		return r, err
	}
	return report{SchemaVersion: 1, Status: "incomplete", StageVerified: true,
			Target: targetName, DeclaredVersion: version, DeclaredSourceCommit: commit, GoToolchain: toolchain, GoBinary: item,
			Missing:    append([]string(nil), missingRoles...),
			Unverified: []string{"embedded-version", "node-runtime-abi-and-addons", "same-instance-go-bots-rooms-and-node-operation", "node-unavailable-with-go-health-green", "worker-operation", "darwin-pty-helper-mode", "native-install-signing-launch"}},
		nil
}

func run(args []string, out io.Writer) error {
	if len(args) != 5 {
		return errors.New("expected absolute stage root, target, version, source commit and independent Go SHA-256")
	}
	r, err := verify(args[0], args[1], args[2], args[3], args[4])
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Tori backend stage verification:", err)
		os.Exit(2)
	}
}
