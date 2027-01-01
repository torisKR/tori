package main

import (
	"errors"
	"testing"

	"github.com/yetone/alma/desktop-native/packaging/tori/stageidentity"
)

// Exercise the actual pure method, not stage/build or any native tool.
func TestToriPreviewInheritedNativeIdentityGate(t *testing.T) {
	for _, target := range []struct{ goos, arch string }{
		{"darwin", "arm64"}, {"darwin", "amd64"}, {"windows", "amd64"}, {"windows", "arm64"}, {"linux", "amd64"},
	} {
		for _, takeover := range []bool{false, true} {
			t.Run(target.goos+"/"+target.arch+map[bool]string{false: "/no-takeover", true: "/takeover"}[takeover], func(t *testing.T) {
				p := &packer{
					goos: target.goos, goarch: target.arch, version: "0.1.0",
					wt: "not-accessed", out: "not-created", proj: "unchanged",
					feedURL: "https://updates.alma.now/", channel: "latest",
					z1: z1Opts{takeover: takeover},
					k2: k2Opts{winInstallDir: "Alma"},
				}
				if err := p.refuseInheritedNativeStage(); !errors.Is(err, stageidentity.ErrNativeStageDisabled) {
					t.Fatalf("inherited native staging not refused: %v", err)
				}
				if p.proj != "unchanged" {
					t.Fatal("refusal changed stage path")
				}
			})
		}
	}
}
