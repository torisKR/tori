// tori-demo exercises Tori's mention planner and logical admission pools with
// synthetic roles. It never starts an agent, calls a provider or reads a project.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/torisKR/tori/internal/bots"
)

const (
	overflowDeadline  = 30 * time.Millisecond
	admissionDeadline = 2 * time.Second
)

type poolReport struct {
	Capacity             int  `json:"capacity"`
	AdmittedAtCapacity   int  `json:"admitted_at_capacity"`
	OverflowTimedOut     bool `json:"overflow_timed_out"`
	AdmittedAfterRelease bool `json:"admitted_after_release"`
}

type report struct {
	Synthetic       bool       `json:"synthetic"`
	Profile         string     `json:"profile"`
	Roles           []string   `json:"roles"`
	NamedPlan       []string   `json:"named_plan"`
	UnmentionedPlan []string   `json:"unmentioned_plan"`
	Thinking        poolReport `json:"thinking"`
	Triage          poolReport `json:"triage"`
	Scope           string     `json:"scope"`
}

type acquireFunc func(context.Context) (func(), error)

func acquireWithDeadline(acquire acquireFunc, timeout time.Duration) (func(), error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return acquire(ctx)
}

func releaseAll(releases []func()) {
	for _, release := range releases {
		release()
	}
}

// fill acquires real permits, not simulated counts. Returning only after every
// acquisition lets the caller hold both independent pools full simultaneously.
func fill(acquire acquireFunc, capacity int) ([]func(), error) {
	releases := make([]func(), 0, capacity)
	for i := 0; i < capacity; i++ {
		release, err := acquireWithDeadline(acquire, admissionDeadline)
		if err != nil {
			releaseAll(releases)
			return nil, fmt.Errorf("could not acquire permit %d/%d: %w", i+1, capacity, err)
		}
		releases = append(releases, release)
	}
	return releases, nil
}

// probe proves a full pool cannot admit a further caller before its deadline,
// then proves returning one permit allows another caller. This does not claim
// that the server exposes a persistent queue or that OS CPU/RAM is bounded.
func probe(acquire acquireFunc, capacity int, held []func()) (poolReport, error) {
	result := poolReport{Capacity: capacity, AdmittedAtCapacity: len(held)}
	extra, err := acquireWithDeadline(acquire, overflowDeadline)
	if err == nil {
		extra()
		return poolReport{}, errors.New("full pool admitted an extra permit")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		return poolReport{}, fmt.Errorf("unexpected full-pool result: %w", err)
	}
	result.OverflowTimedOut = true

	// Release functions from RoomAdmission are idempotent. The caller
	// retains ownership of all original release functions for final cleanup.
	held[len(held)-1]()
	next, err := acquireWithDeadline(acquire, admissionDeadline)
	if err != nil {
		return poolReport{}, fmt.Errorf("could not reacquire returned permit: %w", err)
	}
	defer next()
	result.AdmittedAfterRelease = true
	return result, nil
}

func slugs(profiles []bots.BotProfile) []string {
	result := make([]string, 0, len(profiles))
	for _, p := range profiles {
		result = append(result, p.Slug)
	}
	return result
}

func exercise(profile bots.RoomProfile) (report, error) {
	roles := []bots.BotProfile{
		{ID: "coordinator", Slug: "coordinator", Name: "Coordinator", Enabled: true},
		{ID: "feature", Slug: "feature", Name: "Feature reviewer", Enabled: true},
		{ID: "qa", Slug: "qa", Name: "QA reviewer", Enabled: true},
	}
	admission, err := bots.NewRoomAdmission(profile)
	if err != nil {
		return report{}, err
	}
	limits := admission.Limits()
	named, err := bots.PlanMentionDispatch("@qa Check the sample reward logic.", roles, "", limits.Thinking)
	if err != nil {
		return report{}, err
	}
	unmentioned, err := bots.PlanMentionDispatch("Check the sample reward logic.", roles, "", limits.Thinking)
	if err != nil {
		return report{}, err
	}

	// These two planners return selections only. No agents or external tools
	// execute, and the permits below are separate synthetic workload probes.
	thinking, err := fill(admission.AcquireThinking, limits.Thinking)
	if err != nil {
		return report{}, fmt.Errorf("thinking: %w", err)
	}
	defer releaseAll(thinking)
	triage, err := fill(admission.AcquireTriage, limits.Triage)
	if err != nil {
		return report{}, fmt.Errorf("triage: %w", err)
	}
	defer releaseAll(triage)

	t, err := probe(admission.AcquireThinking, limits.Thinking, thinking)
	if err != nil {
		return report{}, fmt.Errorf("thinking: %w", err)
	}
	r, err := probe(admission.AcquireTriage, limits.Triage, triage)
	if err != nil {
		return report{}, fmt.Errorf("triage: %w", err)
	}

	return report{
		Synthetic: true, Profile: string(profile), Roles: slugs(roles),
		NamedPlan: slugs(named), UnmentionedPlan: slugs(unmentioned),
		Thinking: t, Triage: r,
		Scope: "Offline logical admission probes only; no model calls, external tools, agent processes, store access, CPU or RAM measurements.",
	}, nil
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: tori-demo [--profile eco|focus|balanced] [--lang en|ko] [--json]")
	fmt.Fprintln(w, "Runs a synthetic offline mention-planning and logical admission demo.")
}

func display(out io.Writer, r report, lang string, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(out).Encode(r)
	}
	if lang == "ko" {
		_, err := fmt.Fprintf(out,
			"Tori | 오프라인 모의 데모\n프로필: %s\n합성 역할: %v\n@qa 호출 계획: %v\n호출 대상 미지정: %d개 계획\n실행 %d/%d · 분류 %d/%d\n각 풀이 가득 찬 상태에서 추가 요청 제한 시간 초과 확인. 슬롯 반납 후 각각 새 요청 승인 확인.\n실제 모델, 외부 도구, 에이전트 프로세스, 스토어에는 접근하지 않았습니다. 실행 슬롯 수이며 CPU·메모리 한도가 아닙니다.\n",
			r.Profile, r.Roles, r.NamedPlan, len(r.UnmentionedPlan), r.Thinking.AdmittedAtCapacity, r.Thinking.Capacity, r.Triage.AdmittedAtCapacity, r.Triage.Capacity)
		return err
	}
	_, err := fmt.Fprintf(out,
		"Tori | Synthetic offline demo\nProfile: %s\nSynthetic roles: %v\n@qa mention plan: %v\nNo mention: %d selected\nThinking: %d/%d | Triage: %d/%d\nExtra acquisition timed out with each pool full; each admitted another permit after release.\nNo model calls, external tools, agent processes or store access. Logical slots, not CPU or RAM limits.\n",
		r.Profile, r.Roles, r.NamedPlan, len(r.UnmentionedPlan), r.Thinking.AdmittedAtCapacity, r.Thinking.Capacity, r.Triage.AdmittedAtCapacity, r.Triage.Capacity)
	return err
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("tori-demo", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	profileArg := flags.String("profile", "eco", "logical admission profile")
	lang := flags.String("lang", "en", "display language")
	jsonOutput := flags.Bool("json", false, "language-neutral JSON")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			usage(stdout)
			return 0
		}
		fmt.Fprintln(stderr, err)
		usage(stderr)
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintln(stderr, "unexpected positional argument")
		usage(stderr)
		return 2
	}
	if *lang != "en" && *lang != "ko" {
		fmt.Fprintln(stderr, "lang must be en or ko")
		return 2
	}
	if *profileArg == "" {
		fmt.Fprintln(stderr, "profile must be eco, focus, or balanced")
		return 2
	}
	profile, err := bots.ParseRoomProfile(*profileArg)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	r, err := exercise(profile)
	if err != nil {
		fmt.Fprintln(stderr, "demo failed:", err)
		return 1
	}
	if err := display(stdout, r, *lang, *jsonOutput); err != nil {
		fmt.Fprintln(stderr, "could not write demo result:", err)
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
