// The production verifier intentionally cannot admit a release until an
// independently reviewed native evidence producer and compiled-in trust anchor
// exist. No environment, file or CLI argument can authorize this path.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tori-release-verify readiness|verify-candidate|verify-intent|sign-draft|verify-release|verify-published")
		return 2
	}
	switch args[0] {
	case "readiness", "verify-candidate", "verify-intent", "sign-draft", "verify-release", "verify-published":
		_ = json.NewEncoder(stdout).Encode(map[string]any{"schema_version": 1, "status": "blocked", "candidate_verification_ready": false, "manifest_signing_ready": false, "published_verification_ready": false, "release_ready": false, "reason": "complete reviewed native producer and compiled release manifest trust anchor unavailable"})
		return 2
	default:
		fmt.Fprintln(stderr, "unknown verifier operation")
		return 2
	}
}
func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
