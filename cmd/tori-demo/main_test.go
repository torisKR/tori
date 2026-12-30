package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func runDemo(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestDemoProfilesProduceVerifiedSyntheticResults(t *testing.T) {
	for _, tc := range []struct {
		profile          string
		thinking, triage int
	}{
		{"eco", 2, 2},
		{"focus", 1, 1},
		{"balanced", 6, 8},
	} {
		t.Run(tc.profile, func(t *testing.T) {
			code, out, errOut := runDemo(t, "--json", "--profile", tc.profile)
			if code != 0 || errOut != "" {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			var got struct {
				Synthetic       bool
				Profile         string
				NamedPlan       []string `json:"named_plan"`
				UnmentionedPlan []string `json:"unmentioned_plan"`
				Thinking        struct {
					Capacity             int
					AdmittedAtCapacity   int  `json:"admitted_at_capacity"`
					OverflowTimedOut     bool `json:"overflow_timed_out"`
					AdmittedAfterRelease bool `json:"admitted_after_release"`
				}
				Triage struct {
					Capacity             int
					AdmittedAtCapacity   int  `json:"admitted_at_capacity"`
					OverflowTimedOut     bool `json:"overflow_timed_out"`
					AdmittedAfterRelease bool `json:"admitted_after_release"`
				}
			}
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("invalid JSON: %v, output %q", err, out)
			}
			if !got.Synthetic || got.Profile != tc.profile || len(got.NamedPlan) != 1 || got.NamedPlan[0] != "qa" || got.UnmentionedPlan == nil || len(got.UnmentionedPlan) != 0 {
				t.Fatalf("unexpected demo result: %+v", got)
			}
			if got.Thinking.Capacity != tc.thinking || got.Thinking.AdmittedAtCapacity != tc.thinking || !got.Thinking.OverflowTimedOut || !got.Thinking.AdmittedAfterRelease {
				t.Fatalf("unexpected thinking admission: %+v", got.Thinking)
			}
			if got.Triage.Capacity != tc.triage || got.Triage.AdmittedAtCapacity != tc.triage || !got.Triage.OverflowTimedOut || !got.Triage.AdmittedAfterRelease {
				t.Fatalf("unexpected triage admission: %+v", got.Triage)
			}
		})
	}
}

func TestDemoDefaultsToEcoAndExplainsScope(t *testing.T) {
	code, out, errOut := runDemo(t)
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{
		"Synthetic offline demo", "Profile: eco", "Thinking: 2/2", "Triage: 2/2",
		"@qa", "No model calls", "not CPU or RAM limits",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q: %q", want, out)
		}
	}
}

func TestDemoKoreanOnboarding(t *testing.T) {
	code, out, errOut := runDemo(t, "--lang", "ko", "--profile", "focus")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"오프라인 모의 데모", "프로필: focus", "실행 1/1", "CPU·메모리 한도가 아닙니다", "@qa"} {
		if !strings.Contains(out, want) {
			t.Errorf("Korean output missing %q: %q", want, out)
		}
	}
}

func TestDemoRejectsInvalidFlagsAndPositionals(t *testing.T) {
	for _, args := range [][]string{
		{"--profile", "turbo"},
		{"--profile", ""},
		{"--lang", "fr"},
		{"--unknown"},
		{"extra"},
		{"--profile"},
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			code, out, errOut := runDemo(t, args...)
			if code != 2 || out != "" || errOut == "" {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out, errOut)
			}
		})
	}
}

func TestDemoHelpDoesNotRunAdmission(t *testing.T) {
	code, out, errOut := runDemo(t, "--help")
	if code != 0 || !strings.Contains(out, "Usage:") || errOut != "" || strings.Contains(out, "Thinking: 2/2") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, out, errOut)
	}
}
