package quotas

// The coding agents' logins on the other computers: those added over SSH,
// and on Windows its WSL distros. An agent working there spends what is left
// there, which this computer's logins say nothing about (X: @JuatYao).

import (
	"bytes"
	"context"
	_ "embed"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yetone/alma/server-go/internal/acproutes"
	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/lazyre"
)

// Machine is another computer whose agents' logins are looked at.
type Machine struct {
	Name  string // Herdr Core's
	Label string // what the person knows it by
	Up    bool   // connected: one that isn't is never woken for this
}

const (
	machinesEvery = 3 * time.Minute  // the agents' own notes are read
	machineAsk    = 30 * time.Minute // Codex and Antigravity are asked at most this often
	machineWait   = 70               // seconds for a computer's answer
	machineMark   = "@@alma-quota "
)

//go:embed machines.sh
var machineScript string

var machineMail = lazyre.New(`"emailAddress"\s*:\s*"([^"]{1,200})"`)

// machineLine is the shell line that reads the logins of the computer it
// runs on: in the person's login shell, whose PATH has the agents and whose
// proxy leads to the vendors, else without.
func machineLine(refresh, ask bool) string {
	var b strings.Builder
	for _, v := range []struct {
		name string
		on   bool
	}{{"R", refresh}, {"ASK", ask}} {
		b.WriteString(v.name + "=")
		if v.on {
			b.WriteString("1")
		}
		b.WriteString("\n")
	}
	b.WriteString(machineScript)
	return "ALMA_QUOTA=" + shq(b.String()) + "; export ALMA_QUOTA\n" +
		`s=${SHELL:-$(getent passwd "$(id -un)" 2>/dev/null | cut -d: -f7)}` + "\n" +
		`o=$(TERM=dumb "${s:-/bin/sh}" -ilc 'exec sh -c "$ALMA_QUOTA"' </dev/null 2>/dev/null)` + "\n" +
		`case "$o" in *'` + machineMark + `end'*) printf '%s\n' "$o"; exit 0 ;; esac` + "\n" +
		`PATH="$PATH:$HOME/.local/bin:$HOME/.bun/bin:$HOME/.npm-global/bin:/opt/homebrew/bin:/usr/local/bin" sh -c "$ALMA_QUOTA" </dev/null 2>/dev/null`
}

func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// machineSeen is what is known of one computer's logins, each with when its
// numbers were true.
type machineSeen struct {
	codex, claude, agy codexRead
	asked              time.Time
	answered           bool // successful machine read in the current pass
}

// Machines are the agents' logins on the other computers.
func Machines(list func() ([]Machine, bool), exec func(machine, line string, timeoutS int) ([]byte, error)) Source {
	seen := map[string]*machineSeen{} // one read runs at a time
	return Source{
		Name: "machines", Every: machinesEvery,
		Read: func(ctx context.Context, refresh bool) ([]Account, bool) {
			all, ok := list()
			if !ok {
				return nil, false
			}
			now := time.Now()
			var wg sync.WaitGroup
			known := map[string]*machineSeen{}
			for _, m := range all {
				was := seen[m.Name]
				if was == nil {
					was = &machineSeen{}
				}
				known[m.Name] = was
				was.answered = false
				if !m.Up {
					continue
				}
				ask := refresh || now.Sub(was.asked) >= machineAsk
				wg.Go(func() {
					out, err := exec(m.Name, machineLine(refresh, ask), machineWait)
					if err != nil || !bytes.Contains(out, []byte(machineMark+"end")) {
						return
					}
					was.told(out, now)
					was.answered = true
					if ask {
						was.asked = now
					}
				})
			}
			done := make(chan struct{})
			go func() { wg.Wait(); close(done) }()
			select {
			case <-done:
			case <-ctx.Done():
				// The late one still writes to its own; forget them all.
				seen = map[string]*machineSeen{}
				return nil, false
			}
			seen = known
			var out []Account
			for _, m := range all {
				s := known[m.Name]
				for _, r := range []codexRead{s.claude, s.codex, s.agy} {
					if len(r.Windows) == 0 {
						continue
					}
					a := r.Account
					a.own, a.machine, a.dir, a.Label = true, m.Label, "machine:"+m.Name, m.Label
					a.Windows = slices.Clone(a.Windows)
					if !s.answered && !r.at.IsZero() {
						a.AsOf = r.at.UTC().Format(time.RFC3339)
					}
					out = append(out, dated(a, r.at, claudeFresh))
				}
			}
			return out, true
		},
	}
}

// told takes in one answer. What it doesn't speak of stays as it was, but a
// login that is gone or another now.
func (s *machineSeen) told(out []byte, now time.Time) {
	var login, mail string
	var codex, claude codexRead
	var agy []string
	for _, line := range strings.Split(jsonx.DecodeUTF8(out), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), machineMark)
		if !ok {
			continue
		}
		kind, rest, _ := strings.Cut(rest, " ")
		switch kind {
		case "codex-login":
			login = strings.TrimSpace(rest)
		case "codex":
			if r, ok := codexLimits(strings.NewReader(rest), int64(len(rest))); ok && r.at.After(codex.at) {
				codex = r
			}
		case "codex-now":
			v, _ := jsonx.Parse([]byte(rest))
			if o := obj(v); o != nil {
				if res := obj(o.Val("result")); res != nil {
					if a, ok := codexTold(acproutes.CodexOwnLimits(res)); ok {
						codex = codexRead{Account: a, at: now}
					}
				}
			}
		case "claude-login":
			if m := machineMail.FindStringSubmatch(rest); m != nil {
				mail = m[1]
			}
		case "claude":
			v, _ := jsonx.Parse([]byte("{" + strings.TrimRight(strings.TrimSpace(rest), ",") + "}"))
			if ws, at := claudeNoted(obj(v)); len(ws) > 0 && at.After(claude.at) {
				claude = codexRead{Account: Account{Windows: ws}, at: at}
			}
		case "agy":
			agy = append(agy, rest)
		}
	}
	if login != s.codex.login {
		s.codex = codexRead{}
	}
	if len(codex.Windows) > 0 && !codex.at.Before(s.codex.at) {
		codex.login = login
		s.codex = codex
	}
	if !strings.EqualFold(mail, s.claude.Account.Account) {
		s.claude = codexRead{}
	}
	if len(claude.Windows) > 0 && !claude.at.Before(s.claude.at) {
		claude.Account = Account{Provider: "claude", Name: "Claude Code", Account: mail, Windows: claude.Windows}
		s.claude = claude
	}
	if rows, ok := acproutes.ParseAgyUsage(strings.Join(agy, "\n")); ok && len(rows) > 0 {
		s.agy = codexRead{Account: agyAccount(rows), at: now}
	}
}

// besides are direct accounts with each explicitly matched login once:
// a reset time alone does not identify a login across computers.
func besides(all []Account) []Account {
	return besidesAt(all, time.Now())
}

// isMachineAccount uses the existing private source marker, not a public
// device identity. The display label may be empty.
func isMachineAccount(a Account) bool {
	return a.machine != "" || strings.HasPrefix(a.dir, "machine:")
}

// ambiguousPartial identifies a partial record that would bridge mutually
// contradictory complete identities. Scan only partial direct records and keep
// the original evidence separate; do not infer or publish missing identity.
func ambiguousPartial(all []Account) map[int]bool {
	var blocked map[int]bool
	for i, a := range all {
		// A partial record has exactly one explicit identity field.
		if !a.own || (a.Account == "") == (a.login == "") {
			continue
		}
		var first Account
		for _, b := range all {
			if !b.own || b.Account == "" || b.login == "" || !sameVendor(a, b) || !sameLogin(a, b) {
				continue
			}
			if first.Account == "" {
				first = b
			} else if !sameLogin(first, b) {
				if blocked == nil {
					blocked = make(map[int]bool)
				}
				blocked[i] = true
				break
			}
		}
	}
	return blocked
}

func besidesAt(all []Account, now time.Time) []Account {
	hasMachine := false
	for _, a := range all {
		if a.own && isMachineAccount(a) {
			hasMachine = true
			break
		}
	}
	if !hasMachine {
		return slices.Clone(all)
	}
	blocked := ambiguousPartial(all)
	var out []Account
	var origins []int
next:
	for origin, a := range all {
		if a.own && !blocked[origin] {
			for i, o := range out {
				if (blocked != nil && blocked[origins[i]]) || !o.own || (!isMachineAccount(a) && !isMachineAccount(o)) ||
					!sameVendor(o, a) || !sameLogin(o, a) {
					continue
				}
				// Keep the first local display identity when available.
				// Use the chosen whole sample, not a mixture of its fields.
				display, sample := o, o
				if !isMachineAccount(a) && isMachineAccount(o) {
					display = a
				}
				if newerObservation(o, a, now) && coversUsable(o.at(now), a.at(now)) {
					sample = a
				}
				display.Windows, display.AsOf = sample.Windows, sample.AsOf
				display.Plan, display.Balance = sample.Plan, sample.Balance
				out[i] = display
				continue next
			}
		}
		out = append(out, a)
		if blocked != nil {
			origins = append(origins, origin)
		}
	}
	return out
}

// newerObservation preserves the old undated-over-dated preference and
// additionally compares two dated readings. Never promote a malformed or
// future date over an observation already retained.
func newerObservation(old, candidate Account, now time.Time) bool {
	if old.AsOf == "" {
		return false
	}
	if candidate.AsOf == "" {
		return true
	}
	a, ea := time.Parse(time.RFC3339Nano, old.AsOf)
	b, eb := time.Parse(time.RFC3339Nano, candidate.AsOf)
	return eb == nil && !b.After(now) && (ea != nil || a.After(now) || b.After(a))
}

// Every comparable explicit identity must agree, and at least one must
// match. An anonymous or incomparable observation cannot identify a login.
func sameLogin(a, b Account) bool {
	accounts := a.Account != "" && b.Account != ""
	logins := a.login != "" && b.login != ""
	return (accounts || logins) &&
		(!accounts || strings.EqualFold(a.Account, b.Account)) &&
		(!logins || a.login == b.login)
}
