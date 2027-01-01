package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestProductionGateNeverAdmits(t *testing.T) {
	for _, command := range []string{"readiness", "verify-candidate", "verify-intent", "sign-draft", "verify-release", "verify-published"} {
		t.Run(command, func(t *testing.T) {
			for _, args := range [][]string{{command}, {command, "--release-ready", "true", "--key", "untrusted"}} {
				var out, err bytes.Buffer
				if status := run(args, &out, &err); status != 2 {
					t.Fatal("blocked command exited success")
				}
				var m map[string]any
				if e := json.Unmarshal(out.Bytes(), &m); e != nil {
					t.Fatal(e)
				}
				for _, k := range []string{"candidate_verification_ready", "manifest_signing_ready", "published_verification_ready", "release_ready"} {
					if m[k] != false {
						t.Fatalf("%s not explicitly false", k)
					}
				}
				if m["status"] != "blocked" {
					t.Fatal("invalid status")
				}
			}
		})
	}
}
func TestMissingAndUnknownCommand(t *testing.T) {
	for _, args := range [][]string{nil, {"unknown"}} {
		var out, err bytes.Buffer
		if run(args, &out, &err) != 2 || out.Len() != 0 {
			t.Fatal("unexpected command accepted")
		}
	}
}
