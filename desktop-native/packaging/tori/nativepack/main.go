// Command nativepack is the independent Tori installer recipe entry point.
// Its only successful preview operation is read-only recipe inspection.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/yetone/alma/desktop-native/packaging/tori/payloadverify"
	"github.com/yetone/alma/desktop-native/packaging/tori/stageidentity"
)

var errPreview = errors.New("Tori native build blocked: complete verified payload, target-native signing/installer validation and reviewed release authority unavailable")

// No flag parsing, path resolution, HOME/PATH, native tool, staging write
// or output creation can precede the hard source-only build refusal.
func run(args []string, out io.Writer) error {
	if len(args) > 0 && (args[0] == "build" || args[0] == "readiness") {
		return errPreview
	}
	if len(args) == 0 || args[0] != "plan" {
		return errors.New("expected nativepack readiness, build, or read-only plan")
	}
	opts, err := parsePlan(args[1:])
	if err != nil {
		return err
	}
	id, err := stageidentity.New(opts["--target"], opts["--version"])
	if err != nil {
		return err
	}
	q := payloadverify.Request{Identity: id, SourceCommit: opts["--source-commit"], PayloadRoot: opts["--payload-root"], BackendReceiptPath: opts["--backend-receipt"], BackendReceiptSHA256: opts["--backend-sha256"], NativeEvidencePath: opts["--native-evidence"], NativeEvidenceSHA256: opts["--native-sha256"]}
	if !validVersion(q.Identity, q.SourceCommit, opts["--build-version"]) {
		return errors.New("invalid build version or source commit")
	}
	verified, err := payloadverify.Verify(q)
	if err != nil {
		return err
	}
	p, err := planVerified(q, verified, opts["--build-version"])
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(p)
}
func parsePlan(args []string) (map[string]string, error) {
	names := []string{"--target", "--version", "--build-version", "--source-commit", "--payload-root", "--backend-receipt", "--backend-sha256", "--native-evidence", "--native-sha256"}
	if len(args) != len(names)*2 {
		return nil, errors.New("plan requires exact target/version/source and independently pinned payload evidence arguments")
	}
	opts := map[string]string{}
	for i := 0; i < len(args); i += 2 {
		known := false
		for _, name := range names {
			if name == args[i] {
				known = true
			}
		}
		if !known || opts[args[i]] != "" || args[i+1] == "" {
			return nil, errors.New("unexpected, empty or duplicate plan option")
		}
		opts[args[i]] = args[i+1]
	}
	return opts, nil
}
func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
