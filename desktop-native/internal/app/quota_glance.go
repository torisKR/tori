package app

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/herdr"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// What is left on the accounts the agents run on, in the sidebar's foot: a
// mark and a figure each, every account and window in the panel a click
// opens (X: @Coffee12s). The figures were one page deep in Settings, a
// provider at a time.

const (
	quotaEvery   = time.Minute     // the server answers from what it has kept
	quotaAgain   = 3 * time.Second // some were still being read
	quotaFresh   = 15 * time.Second
	quotaMarkMax = 4
	quotaLow     = 10 // percent left from which a figure stands out
	quotaPinKey  = "alma-quota-pins"
	quotaWinKey  = "alma-quota-windows"

	quotaPanelW = 356
	quotaPanelH = 600
	quotaTrackH = 5
	quotaNameW  = 96 // the windows' names, so every bar starts at one line
	quotaLeftW  = 34
	quotaResetW = 88
)

type quotaGlance struct {
	from map[string]*quotaFrom // by computer; "" is this one
	open bool
	pres presence
	pins []string // the accounts chosen for the foot, by id; nil until read
	// wins are the windows chosen as an account's figures, by its id
	// (quotaWinID); an account without any shows its tightest.
	wins map[string][]string
	read bool
}

// quotaFrom is what one computer's server said.
type quotaFrom struct {
	at                   time.Time // of the last answer or ask
	lastOK               time.Time // transport response, not a vendor observation
	failed, disconnected bool
	generation           uint64 // invalidates a reply from a disconnected tunnel
	label                string
	remote               bool         // this is a paired server, not a local legacy route
	kiroReported         int          // eligible panes in the selected live server snapshot, not processes or logins
	store                *herdr.Store // actual paired connection scope, not URL or label
	client               *api.Client  // local connection scope
	busy                 bool
	spin                 bool // asked by the refresh button
	off                  bool // a server from before the route
	pending              bool
	armed                bool
	accounts             []api.QuotaAccount
	ask                  func(ctx context.Context, refresh bool) (api.QuotaReply, bool, error)
}

// quotaHere is this computer's.
func (a *App) quotaHere() *quotaFrom {
	if !a.featOn(featQuota) || a.client == nil {
		return nil
	}
	f := a.quotaForHost("")
	if f.client != a.client {
		f.quotaDisconnect()
		f = &quotaFrom{client: a.client}
		a.sb.quota.from[""] = f
	}
	f.kiroReported = 0 // the Alma sidebar has no selected Herdr snapshot
	return a.quotaBy("", func() func(context.Context, bool) (api.QuotaReply, bool, error) {
		if a.client == nil {
			return nil
		}
		client := a.client
		return func(ctx context.Context, refresh bool) (api.QuotaReply, bool, error) {
			r, err := client.Quotas(ctx, refresh)
			return r, api.BrOaMissing(err), err
		}
	})
}

// quotaOf is the selected computer's: another one's agents run on the
// accounts signed in there.
func (a *App) quotaOf(sel hdsSel) *quotaFrom {
	if sel.Reg == nil || sel.Host == nil || sel.Host.ID == "" ||
		sel.Host.Remote == (sel.Host.ID == herdr.LocalHostID) || sel.Reg.State().Selected != sel.Host.ID {
		return nil // an unknown or incoherent Herdr host is not the local server
	}
	if !sel.Host.Remote {
		f := a.quotaHere()
		if f != nil {
			f.kiroReported = quotaKiroSelected(sel)
		}
		return f
	}
	if !a.featOn(featQuota) || sel.Reg.Running(sel.Host.ID) != sel.Store {
		return nil
	}
	f := a.quotaForHost(sel.Host.ID)
	if f.store != sel.Store {
		f.quotaDisconnect()
		f = &quotaFrom{store: sel.Store}
		a.sb.quota.from[sel.Host.ID] = f
	}
	f.label, f.remote = sel.Host.Label, true
	f.kiroReported = quotaKiroSelected(sel)
	if sel.Store == nil || sel.Store.Backend == nil || sel.Store.Backend.HostID != sel.Host.ID || !sel.Store.State().Connected {
		f.quotaDisconnect()
		return f
	}
	be := sel.Store.Backend
	return a.quotaBy(sel.Host.ID, func() func(context.Context, bool) (api.QuotaReply, bool, error) {
		return func(ctx context.Context, refresh bool) (out api.QuotaReply, off bool, err error) {
			method, path := api.QuotaPath(refresh)
			r, err := be.Request(ctx, method, path, nil, nil)
			if err != nil {
				return out, false, err
			}
			if !r.OK {
				return out, r.Status == http.StatusNotFound || r.Status == http.StatusForbidden, errQuotaStatus
			}
			err = json.Unmarshal(r.Raw, &out)
			return out, false, err
		}
	})
}

// Only already-received, selected, live snapshot evidence is used. Terminal
// metadata describes a reported pane, not a verified process or login.
func quotaKiroSelected(sel hdsSel) int {
	if sel.Reg == nil || sel.Host == nil || sel.Store == nil || sel.Store.Backend == nil ||
		sel.Reg.Running(sel.Host.ID) != sel.Store {
		return 0
	}
	hosts := sel.Reg.State()
	if hosts.Selected != sel.Host.ID {
		return 0
	}
	for _, h := range hosts.Hosts {
		if h.ID != sel.Host.ID {
			continue
		}
		// A known tunnel closure/repair wins over a socket snapshot that
		// has not yet received its disconnect event.
		if h.Remote != sel.Host.Remote || h.Remote && h.Status != nil &&
			(h.Status.State != herdr.TunnelReady || h.Status.Repair) {
			return 0
		}
		return quotaKiroTerminalCount(h.ID, sel.Store.Backend.HostID, sel.Store.State())
	}
	return 0
}

func quotaKiroTerminalCount(selectedHost, backendHost string, st herdr.State) int {
	if selectedHost == "" || selectedHost != backendHost || !st.Connected || !st.Live ||
		!slices.ContainsFunc(st.Snapshot.Panes, func(p herdr.Pane) bool { return p.Agent == "kiro" }) {
		return 0
	}
	// Require an exact, unambiguous workspace on this connection, not a
	// folded workspace alias or another machine's terminal address.
	local := map[string]bool{}
	for _, w := range st.Snapshot.Workspaces {
		_, seen := local[w.ID]
		local[w.ID] = w.ID != "" && w.Machine == "" && !seen
	}
	type observation struct {
		workspace string
		eligible  bool
	}
	seen := map[string]observation{}
	for _, pane := range st.Snapshot.Panes {
		address, hc := strings.CutPrefix(pane.ID, "hc:")
		eligible := hc && address != "" && strings.TrimSpace(address) == address && !strings.Contains(address, "/") &&
			pane.Agent == "kiro" && !pane.Sleeping && pane.Disconnected == nil && local[pane.WorkspaceID]
		if was, duplicate := seen[pane.ID]; duplicate {
			eligible = eligible && was.eligible && was.workspace == pane.WorkspaceID
		}
		seen[pane.ID] = observation{workspace: pane.WorkspaceID, eligible: eligible}
	}
	count := 0
	for _, o := range seen {
		if o.eligible {
			count++
		}
	}
	return count
}

func (f *quotaFrom) quotaPanelAvailable() bool {
	return f != nil && (!f.off || f.remote)
}

func (f *quotaFrom) quotaCanFetch() bool {
	return f != nil && !f.off && !f.busy && !f.disconnected && f.ask != nil
}

type quotaError string

func (e quotaError) Error() string { return string(e) }

const errQuotaStatus = quotaError("quotas: not answered")

func (a *App) quotaBy(host string, ask func() func(context.Context, bool) (api.QuotaReply, bool, error)) *quotaFrom {
	if !a.featOn(featQuota) {
		return nil
	}
	fn := ask()
	if fn == nil {
		return nil
	}
	f := a.quotaForHost(host)
	f.disconnected = false
	f.ask = fn // through the connection of now
	wait := quotaEvery
	if f.pending {
		wait = quotaAgain
	}
	if since := time.Since(f.at); !f.off && since >= wait {
		a.quotaFetch(f, false)
	} else if !f.off && !f.busy && !f.armed {
		// One frame when the next ask is due, which asks if the foot is
		// still shown; none while the window is out of sight.
		f.armed = true
		time.AfterFunc(wait-since, func() {
			a.updateIf(func() bool {
				f.armed = false
				return a.win == nil || (a.win.IsVisible() && !a.win.IsMinimized())
			})
		})
	}
	return f
}

func (a *App) quotaForHost(host string) *quotaFrom {
	g := &a.sb.quota
	if g.from == nil {
		g.from = map[string]*quotaFrom{}
	}
	f := g.from[host]
	if f == nil {
		f = &quotaFrom{}
		g.from[host] = f
	}
	return f
}

func (f *quotaFrom) quotaDisconnect() {
	f.kiroReported = 0
	if !f.disconnected {
		f.generation++
		f.disconnected = true
		f.failed = true
		f.pending = false
	}
	f.ask = nil
}

func (f *quotaFrom) cachedAt(now time.Time) bool {
	return f.failed || f.disconnected || !f.lastOK.IsZero() && now.Sub(f.lastOK) > 2*quotaEvery
}

func (f *quotaFrom) quotaComplete(r api.QuotaReply, off bool, err error, now time.Time, generation uint64) bool {
	spun := f.spin
	f.busy, f.spin = false, false
	if generation != f.generation || f.disconnected {
		return true
	}
	before := f.cachedAt(now)
	wasPending, wasOff := f.pending, f.off
	f.at, f.off = now, off
	f.pending = err == nil && r.Pending
	if off {
		r.Accounts = nil
		f.lastOK = time.Time{}
		f.failed = false
	} else if err != nil {
		f.failed = true
		return !before || spun || wasPending || wasOff != f.off
	}
	if !off {
		f.lastOK = now
		f.failed = false
	}
	same := reflect.DeepEqual(f.accounts, r.Accounts)
	f.accounts = r.Accounts
	return !same || spun || f.pending || wasPending || before || wasOff != f.off
}

func (a *App) quotaFetch(f *quotaFrom, refresh bool) {
	if !f.quotaCanFetch() {
		return
	}
	f.busy, f.spin, f.at = true, refresh, time.Now()
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ask, generation := f.ask, f.generation
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
		defer cancel()
		r, off, err := ask(ctx, refresh)
		a.updateIf(func() bool {
			return f.quotaComplete(r, off, err, time.Now(), generation)
		})
	}()
}

// ---- the figures ----

// quotaLeft is what is left of the account in percent, and the window that
// says so: its tightest one, of the group of models with the most left when
// it counts by group. Antigravity's is Gemini's: what it lends of Claude and
// GPT hid that Gemini was nearly used up (X: @Gordo_Cheung). A window of one
// model only ("7 days · Fable") is not the account's. ok is false when no
// window gives a figure.
func quotaLeft(q *api.QuotaAccount) (left float64, by api.GatewayQuotaWindow, ok bool) {
	type tight struct {
		left float64
		by   api.GatewayQuotaWindow
	}
	var groups []string
	least := map[string]tight{}
	for pass := 0; pass < 2 && len(groups) == 0; pass++ {
		for _, w := range q.Windows {
			if w.Text != "" || w.Unlimited || (pass == 0 && strings.Contains(w.Name, " · ")) {
				continue
			}
			l := max(0, min(100, 100-w.Used))
			t, seen := least[w.Group]
			if !seen {
				groups = append(groups, w.Group)
			}
			if !seen || l < t.left {
				least[w.Group] = tight{l, w}
			}
		}
	}
	if quotaVendor(q) == "agy" {
		own := slices.DeleteFunc(slices.Clone(groups), func(g string) bool { return !strings.Contains(strings.ToLower(g), "gemini") })
		if len(own) > 0 {
			groups = own
		}
	}
	for i, g := range groups {
		if t := least[g]; i == 0 || t.left > left {
			left, by, ok = t.left, t.by, true
		}
	}
	return left, by, ok
}

// quotaWinID names a window within its account.
func quotaWinID(w api.GatewayQuotaWindow) string { return w.Group + "|" + w.Name }

// quotaMark is one figure in the foot, and the window it is of.
type quotaMark struct {
	text string
	low  bool
	by   api.GatewayQuotaWindow
	win  bool // by is set
}

// quotaFigures are the account's figures in the foot: the windows chosen for
// it, in the panel's order, else the one that says what is left.
func quotaFigures(q *api.QuotaAccount, wins []string) (out []quotaMark) {
	if len(wins) > 0 {
		for _, w := range quotaByGroup(q.Windows) {
			if w.Text == "" && !w.Unlimited && slices.Contains(wins, quotaWinID(w)) {
				left := max(0, min(100, 100-w.Used))
				out = append(out, quotaMark{brOaPct(math.Round(left)), left <= quotaLow, w, true})
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	text, low := quotaFigure(q)
	if text == "" {
		return nil
	}
	_, by, ok := quotaLeft(q)
	return []quotaMark{{text, low, by, ok}}
}

// quotaFigure is the account's figure in the foot when none is chosen.
func quotaFigure(q *api.QuotaAccount) (text string, low bool) {
	if left, _, ok := quotaLeft(q); ok {
		return brOaPct(math.Round(left)), left <= quotaLow
	}
	return q.Balance, false
}

// quotaVendor names whose account it is: the agent it is for when there is
// one.
func quotaVendor(q *api.QuotaAccount) string {
	switch p := strings.ToLower(q.Provider); p {
	case "claude", "anthropic", "claude-subscription":
		return "claude"
	case "codex", "openai", "chatgpt":
		return "codex"
	case "agy", "agy-cli", "agy-tui", "antigravity":
		return "agy"
	case "grok", "xai":
		return "grok"
	case "opencode", "opencode-go", "opencode-zen":
		return "opencode"
	default:
		return p
	}
}

// quotaOrder is the accounts as listed: the agents' own vendors first, each
// vendor's together.
func quotaOrder(all []api.QuotaAccount) []*api.QuotaAccount {
	rank := map[string]int{"claude": 0, "codex": 1, "agy": 2}
	out := make([]*api.QuotaAccount, len(all))
	for i := range all {
		out[i] = &all[i]
		if v := quotaVendor(&all[i]); !quotaRanked(rank, v) {
			rank[v] = len(rank)
		}
	}
	slices.SortStableFunc(out, func(x, y *api.QuotaAccount) int {
		return rank[quotaVendor(x)] - rank[quotaVendor(y)]
	})
	return out
}

func quotaRanked(rank map[string]int, v string) bool { _, ok := rank[v]; return ok }

// quotaChosen are the accounts for the foot: the ones pinned, else each
// vendor's: those with a window chosen, or the one with the most left, which
// is the one to go on with. This computer's logins stand before another's:
// work here can't go on with those.
func quotaChosen(list []*api.QuotaAccount, pins []string, wins map[string][]string) (out []*api.QuotaAccount) {
	for _, q := range list {
		if text, _ := quotaFigure(q); text != "" && slices.Contains(pins, q.ID) {
			out = append(out, q)
		}
	}
	if len(out) > 0 {
		return out
	}
	at, picked := map[string]int{}, map[string]bool{}
	for _, q := range list {
		if len(wins[q.ID]) > 0 {
			picked[quotaVendor(q)] = true
		}
	}
	for _, q := range list {
		left, _, ok := quotaLeft(q)
		if !ok {
			continue // a bare balance only when asked for
		}
		v := quotaVendor(q)
		i, seen := at[v]
		if picked[v] {
			if len(wins[q.ID]) > 0 {
				out = append(out, q)
			}
		} else if !seen {
			at[v] = len(out)
			out = append(out, q)
		} else if far := q.Machine != ""; far != (out[i].Machine != "") {
			if !far {
				out[i] = q
			}
		} else if most, _, _ := quotaLeft(out[i]); left > most {
			out[i] = q
		}
	}
	return out
}

func (g *quotaGlance) load() {
	if g.read {
		return
	}
	g.read = true
	if raw, ok := cvLocalGet(quotaPinKey); ok {
		_ = json.Unmarshal([]byte(raw), &g.pins)
	}
	if raw, ok := cvLocalGet(quotaWinKey); ok {
		_ = json.Unmarshal([]byte(raw), &g.wins)
	}
}

func (g *quotaGlance) pinned() []string {
	g.load()
	return g.pins
}

func (g *quotaGlance) windows() map[string][]string {
	g.load()
	return g.wins
}

func (g *quotaGlance) keep(pins []string, wins map[string][]string) {
	g.pins, g.wins = pins, wins
	raw, _ := json.Marshal(pins)
	cvLocalSet(quotaPinKey, string(raw))
	raw, _ = json.Marshal(wins)
	cvLocalSet(quotaWinKey, string(raw))
}

// togglePin puts an account in the foot or takes it out, with the windows
// chosen of it. The first one pinned keeps the accounts that already have a
// window chosen: theirs were put there too.
func (g *quotaGlance) togglePin(id string) {
	pins, wins := slices.Clone(g.pinned()), maps.Clone(g.windows())
	if i := slices.Index(pins, id); i >= 0 {
		pins = slices.Delete(pins, i, i+1)
		delete(wins, id)
	} else {
		if len(pins) == 0 {
			pins = slices.Sorted(maps.Keys(wins))
		}
		if !slices.Contains(pins, id) {
			pins = append(pins, id)
		}
	}
	g.keep(pins, wins)
}

// toggleWindow makes a window one of its account's figures in the foot, or
// no longer one. With accounts pinned, the account is pinned with it.
func (g *quotaGlance) toggleWindow(id, win string) {
	pins, wins := slices.Clone(g.pinned()), maps.Clone(g.windows())
	if wins == nil {
		wins = map[string][]string{}
	}
	of := slices.Clone(wins[id])
	if i := slices.Index(of, win); i >= 0 {
		of = slices.Delete(of, i, i+1)
	} else {
		of = append(of, win)
		if len(pins) > 0 && !slices.Contains(pins, id) {
			pins = append(pins, id)
		}
	}
	if wins[id] = of; len(of) == 0 {
		delete(wins, id)
	}
	g.keep(pins, wins)
}

// quotaTip is a figure's line in the tooltip.
func quotaTip(q *api.QuotaAccount, m quotaMark, now time.Time) string {
	s := q.Name
	if q.Label != "" {
		s += " · " + q.Label
	}
	if m.win {
		s += " · " + gwQuotaWindowName(m.by) + " · " + brOaClT("left", "{{pct}} left", "pct", m.text)
		if m.by.ResetsAt != "" {
			s += " · " + brOaClT("resetsAt", "resets {{time}}", "time", brOaResetTime(m.by.ResetsAt, now))
		}
	} else if q.Balance != "" {
		s += " · " + q.Balance
	}
	return s
}

// quotaIcon is the account's mark in one grey.
func quotaIcon(c *ui.Context, p *theme.Palette, q *api.QuotaAccount, box float32) {
	switch v := quotaVendor(q); v {
	case "claude", "codex", "agy", "grok", "opencode", "devin":
		hdsAgentMarkSized(c, p, v, box, true)
	default:
		ui.Row(c).Size(box, box).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, quotaBrand(q)).Size(box-1, box-1).TextColor(hdsAgentMarkInk(p))
		})
	}
}

var quotaBrands map[string]string // provBrand's ids, by lower case

// quotaBrand finds the vendor's mark by the icon a gateway names
// ("deepseek-color") or the provider's own name ("kimi-code-cn").
func quotaBrand(q *api.QuotaAccount) *ui.SVG {
	if quotaBrands == nil {
		quotaBrands = map[string]string{}
		for id := range provBrandData {
			quotaBrands[strings.ToLower(id)] = id
		}
	}
	head, _, _ := strings.Cut(strings.ToLower(q.Provider), "-")
	icon := strings.TrimSuffix(strings.ToLower(q.Icon), "-color")
	for _, k := range []string{icon, strings.ReplaceAll(strings.ToLower(q.Provider), "-", ""), head} {
		if id, ok := quotaBrands[k]; ok && k != "" {
			if b := provBrand(id); b != nil {
				return b
			}
		}
	}
	return siProvBlocks
}

// ---- the foot ----

const (
	quotaMarkBox = 12
	quotaMarkGap = 3.5
	quotaMarkFig = 5 // between two figures of one account
	quotaMarkSep = 8
	quotaMarkPad = 5.6875
)

// quotaShown is an account in the foot with its figures.
type quotaShown struct {
	q      *api.QuotaAccount
	figs   []quotaMark
	chosen bool // the figures were, in the panel
}

// quotaFit leaves out what a foot with room for that much has no place for,
// from the end: the accounts Alma picked itself before a figure someone
// chose.
func quotaFit(marks []quotaShown, room float32, wide func(text string) float32) []quotaShown {
	if len(marks) > quotaMarkMax {
		marks = marks[:quotaMarkMax]
	}
	marks = slices.Clone(marks) // what is left out here is asked for again
	for len(marks) > 0 {
		need := float32(len(marks)-1) * quotaMarkSep
		last := len(marks) - 1
		for i, m := range marks {
			need += quotaMarkBox + quotaMarkGap + float32(len(m.figs)-1)*quotaMarkFig
			for _, f := range m.figs {
				need += wide(f.text)
			}
			if !m.chosen {
				last = i
			}
		}
		if need <= room {
			break
		}
		if m := &marks[last]; m.chosen && len(m.figs) > 1 {
			m.figs = m.figs[:len(m.figs)-1]
		} else {
			marks = slices.Delete(marks, last, last+1)
		}
	}
	return marks
}

// listed is the chosen accounts with their figures.
func (g *quotaGlance) listed(list []*api.QuotaAccount) []quotaShown {
	var marks []quotaShown
	for _, q := range quotaChosen(list, g.pinned(), g.windows()) {
		wins := g.windows()[q.ID]
		if figs := quotaFigures(q, wins); len(figs) > 0 {
			marks = append(marks, quotaShown{q, figs, len(wins) > 0})
		}
	}
	return marks
}

func quotaWide(c *ui.Context) func(text string) float32 {
	return func(text string) float32 {
		tw, _ := c.MeasureText(0, ui.Span{Text: text, Size: 11, Weight: 500})
		return tw + 1
	}
}

// quotaRoomFor is how many figures a foot with room for that much shows.
func (a *App) quotaRoomFor(c *ui.Context, f *quotaFrom, room float32) int {
	if f == nil || f.off || len(f.accounts) == 0 {
		return 0
	}
	n := 0
	for _, m := range quotaFit(a.sb.quota.listed(quotaOrder(f.accounts)), room-2*quotaMarkPad, quotaWide(c)) {
		n += len(m.figs)
	}
	return n
}

// quotaMarks draws as many of the chosen accounts as fit in a foot w wide
// with taken of it in use.
func (a *App) quotaMarks(c *ui.Context, p *theme.Palette, f *quotaFrom, w, taken float32) {
	g := &a.sb.quota
	if !f.quotaPanelAvailable() {
		g.open = false
		return
	}
	list := quotaOrder(f.accounts)
	if f.off {
		list = nil // a denied route never presents cached figures
	}
	marks := quotaFit(g.listed(list), w-taken-2*quotaMarkPad, quotaWide(c))
	if f.cachedAt(time.Now()) {
		marks = nil
	}
	var tips []string
	now := time.Now()
	for _, m := range marks {
		for _, f := range m.figs {
			tips = append(tips, quotaTip(m.q, f, now))
		}
	}
	title := i18n.T("sidebar.quota.title", "Quota left")
	if len(marks) == 0 {
		if w == 0 {
			c.AnimationFrame()
		} else if !g.open && w-taken < 2*quotaMarkPad+quotaWide(c)(i18n.T("sidebar.quota.usage", "Usage")) {
			return
		}
	}
	b := ui.ButtonBase(c.Key("quota")).Shrink(0).Height(iconBtn).Padding(0, quotaMarkPad).Gap(quotaMarkSep).Radius(8.125).
		AlignItems(ui.Center).Label(title + ": " + strings.Join(tips, ", "))
	if !g.open {
		b.Tooltip(strings.Join(tips, "\n"))
	}
	if b.Hovered() || g.open {
		b.Background(p.Muted.Alpha(0.5))
	}
	b.Transition(colorFade(hoverDuration))
	b.Children(func() {
		if len(marks) == 0 {
			ui.Text(c, i18n.T("sidebar.quota.usage", "Usage")).FontSize(11).TextColor(p.MutedForeground)
		}
		for _, m := range marks {
			ui.Row(c.Key(m.q.ID)).Gap(quotaMarkGap).AlignItems(ui.Center).Shrink(0).Children(func() {
				quotaIcon(c, p, m.q, quotaMarkBox)
				for i, f := range m.figs {
					fg := p.MutedForeground
					if f.low {
						fg = brOaRed500
					}
					if m.q.AsOf != "" {
						fg = fg.Alpha(0.55) // the figure of an earlier day
					}
					t := ui.Text(c, f.text).FontSize(11).FontWeight(500).LineHeight(lhXs).TextColor(fg).NoWrap()
					if i > 0 {
						t.Margin(0, 0, 0, quotaMarkFig-quotaMarkGap)
					}
				}
			})
		}
	})
	if b.Clicked() {
		g.open = !g.open
		if g.open && f.quotaCanFetch() && time.Since(f.at) > quotaFresh {
			a.quotaFetch(f, false)
		}
	}
	a.quotaPanel(c, p, b, f, list, title)
}

// quotaPanel is every account with its windows, over the foot.
func (a *App) quotaPanel(c *ui.Context, p *theme.Palette, b ui.Element, f *quotaFrom, list []*api.QuotaAccount, title string) {
	g := &a.sb.quota
	if !g.pres.shown(g.open) {
		return
	}
	keep := true
	ui.PopoverBase(c, b, &keep, func(panel ui.Element) {
		// A usage panel is an opaque sheet, not a frosted menu. Avoid
		// backdrop sampling for an often-open control; keep the existing
		// popover lifecycle and retro-theme menu styling.
		ww, wh := c.Size()
		width := float32(quotaPanelW)
		height := float32(quotaPanelH)
		if ww > 0 {
			width = max(0, min(width, ww-12))
		}
		if wh > 0 {
			height = max(0, min(height, wh-48))
		}
		w3Menu(panel.Width(width).MaxHeight(height).Padding(6).Gap(4).Radius(12).
			Clip().Background(p.Popover).Border(1, p.Border))
		panel.AttachTo(b, ui.AnchorTopLeft, ui.AnchorBottomLeft).Margin(0, 0, 6.5, 0)
		v := g.pres.progress(panel, g.open, radixDuration, ui.CubicBezier(.23, 1, .32, 1))
		sc := .95 + .05*v
		panel.TransformOrigin(0, 1).Opacity(v).Scale(sc, sc)
		if !g.open {
			panel.IgnoreInput(true)
		}
		panel.Children(func() {
			source := i18n.T("sidebar.quota.reportedByServer", "Reported by this server; may include other computers.")
			hostName := f.label
			if !f.remote {
				hostName = hdsHostName(nil)
			}
			ui.Row(c.Key("quota-head")).Shrink(0).Padding(4, 4).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(p.PopoverForeground).MaxLines(1).Ellipsis("…").Tooltip(title)
					if hostName != "" {
						ui.Text(c, hostName).FontSize(11).TextColor(p.SecondaryFg).MaxLines(1).Ellipsis("…").Tooltip(hostName)
					}
				})
				label := i18n.T("common.refresh", "Refresh")
				rb := ui.ButtonBase(c.Key("refresh")).Size(22.75, 22.75).Shrink(0).Radius(radiusSm).Justify(ui.Center).AlignItems(ui.Center).
					Label(label).Tooltip(label).Disabled(!f.quotaCanFetch())
				if rb.Hovered() && !f.busy {
					rb.Background(p.Muted)
				}
				rb.Children(func() {
					if f.spin {
						provSpinner(c, rb, brOaIRefreshCw, 11.375, p.MutedForeground)
					} else {
						ui.Icon(c, brOaIRefreshCw).Size(11.375, 11.375).TextColor(p.MutedForeground)
					}
				})
				if rb.Clicked() && f.quotaCanFetch() {
					a.quotaFetch(f, true)
				}
				// Off is here, where the figures are: in Settings alone nobody
				// found it (X: @daijie).
				off := i18n.T("sidebar.quota.off", "Turn off")
				ob := ui.ButtonBase(c.Key("off")).Size(22.75, 22.75).Shrink(0).Radius(radiusSm).Justify(ui.Center).AlignItems(ui.Center).
					Label(off).Tooltip(off)
				if ob.Hovered() {
					ob.Background(p.Muted)
				}
				ob.Children(func() {
					ui.Icon(c, sbIEyeOff).Size(11.375, 11.375).TextColor(p.MutedForeground)
				})
				if ob.Clicked() {
					a.quotaTurn(false)
				}
			})
			now := time.Now()
			ui.Column(c.Key("quota-provenance")).Shrink(0).Radius(8).Padding(8).Gap(4).
				Background(p.Secondary).Children(func() {
				ui.Text(c, source).FontSize(11).TextColor(p.SecondaryFg)
				if f.off {
					ui.Text(c, i18n.T("sidebar.quota.pairedUnavailable", "Usage is unavailable through this paired server; current usage unknown.")).FontSize(11).FontWeight(500).TextColor(p.SecondaryFg)
					if f.disconnected {
						ui.Text(c, i18n.T("sidebar.quota.disconnected", "Computer disconnected; current usage unknown")).FontSize(11).TextColor(p.SecondaryFg)
					}
				} else if f.cachedAt(now) {
					msg := i18n.T("sidebar.quota.cached", "Last reported values; current usage unknown")
					if f.disconnected {
						msg = i18n.T("sidebar.quota.disconnected", "Computer disconnected; current usage unknown")
					}
					ui.Text(c, msg).FontSize(11).FontWeight(500).TextColor(p.SecondaryFg)
				} else if f.pending {
					ui.Text(c, i18n.T("common.loading", "Loading…")).FontSize(11).FontWeight(500).TextColor(p.SecondaryFg)
				} else if len(list) == 0 {
					ui.Text(c, i18n.T("sidebar.quota.notReported", "No usage reported yet")).FontSize(11).TextColor(p.SecondaryFg)
				}
				// lastOK is a transport response, not a vendor observation.
				// Keep the two times separate: rows have their own AsOf.
				if !f.off && !f.lastOK.IsZero() {
					ui.Text(c, i18n.T("sidebar.quota.responseAt", "Last server response")+": "+brOaResetTime(f.lastOK.UTC().Format(time.RFC3339), now)).FontSize(11).TextColor(p.SecondaryFg)
				}
			})
			ui.Scroll(c.Key("quota-list")).Grow(1).Shrink(1).Children(func() {
				ui.Column(c).Children(func() {
					for i, q := range list {
						if i > 0 {
							ui.Box(c.Key("line-"+q.ID)).Height(1).Shrink(0).Margin(0, 6.5).Background(p.Border.Alpha(0.6))
						}
						a.quotaRow(c, p, q)
					}
					// Gateway cards cannot prove a terminal or login on this
					// connection. Show independent evidence even if one says Kiro.
					msg := i18n.T("sidebar.quota.kiroTerminalUnknown", "Kiro terminal presence, login and current usage unknown for this connection.")
					if f.kiroReported > 0 && !f.disconnected {
						msg = i18n.T("sidebar.quota.kiroTerminalReported", "Kiro terminal reported on this connection ({{count}}); login and usage unknown.", "count", f.kiroReported)
					}
					ui.Column(c.Key("quota-kiro-status")).Radius(8).Padding(8).Margin(4, 0, 0, 0).
						Border(1, p.Border).Children(func() {
						ui.Text(c, msg).FontSize(11).TextColor(p.PopoverForeground)
					})
				})
			})
		})
	})
	if !keep {
		g.open = false
	}
}

// quotaTurn shows the figures, or takes them away: the same check as Settings
// → General → Features to show. Hidden, no server asks a vendor for them.
func (a *App) quotaTurn(on bool) {
	r := a.rcRoot()
	was, _ := r.localTree()["general"].(map[string]any)
	next := maps.Clone(was)
	if next == nil {
		next = map[string]any{}
	}
	ids := []any{}
	if l, ok := was["hiddenFeatures"].([]any); ok {
		ids = slices.DeleteFunc(slices.Clone(l), func(v any) bool { return v == featQuota })
	}
	if !on {
		ids = append(ids, featQuota)
	}
	next["hiddenFeatures"] = ids
	write := r.settingsWrite(map[string]any{"general": next})
	if write == nil {
		return
	}
	a.sb.quota.open = false
	r.localTreeSet("general", next)
	if s := &r.sw; s.saved != nil { // an open settings window shows it, and does not write it back
		if g, ok := s.saved["general"].(map[string]any); ok {
			g["hiddenFeatures"] = slices.Clone(ids)
		}
		if s.local != nil {
			s.set(hiddenFeaturesPath, slices.Clone(ids))
		}
	}
	go func() {
		if err := write(); err != nil {
			a.update(func() { a.showError(err.Error()) })
		}
	}()
	if on {
		return
	}
	it := a.pushToast(toastPlain, i18n.T("sidebar.quota.offDone", "Quota left is off"),
		i18n.T("sidebar.quota.offHint", "Nothing is read any more. Turn it on again in Settings → General → Features to show."))
	it.action = i18n.T("common.undo", "Undo")
	it.onAction = func() { a.quotaTurn(true) }
}

// quotaResetTime is short enough for its column: the hour within a day, the
// date after that. The tooltip has both.
func quotaResetTime(iso string, now time.Time) string {
	t, err := time.Parse(time.RFC3339Nano, iso)
	if err != nil {
		return iso
	}
	if t = t.Local(); t.Sub(now) < 24*time.Hour {
		return fxSysTime(t)
	}
	return fxSysMonthDay(t)
}

// quotaByGroup puts the windows of one group of models together, in the
// order the groups come in.
func quotaByGroup(all []api.GatewayQuotaWindow) []api.GatewayQuotaWindow {
	at := map[string]int{}
	for i, w := range all {
		if _, ok := at[w.Group]; !ok {
			at[w.Group] = i
		}
	}
	if len(at) < 2 {
		return all
	}
	out := slices.Clone(all)
	slices.SortStableFunc(out, func(x, y api.GatewayQuotaWindow) int { return at[x.Group] - at[y.Group] })
	return out
}

// The default light/dark popovers wear a restrained Tori blue, amber and
// red. Custom palettes keep the original meter colours; their surfaces may
// have a different luminance. Text always carries the exact remaining value.
var (
	quotaMeterLight = [...]ui.Color{ui.Hex("#3155ac"), ui.Hex("#83521b"), ui.Hex("#a9364f")}
	quotaMeterDark  = [...]ui.Color{ui.Hex("#9eb8ff"), ui.Hex("#efc385"), ui.Hex("#ff9fae")}
)

func quotaMeterInk(p *theme.Palette, left float64) ui.Color {
	i := 0
	if left <= quotaLow {
		i = 2
	} else if left <= 30 {
		i = 1
	}
	c := p.Popover
	if c.R == 255 && c.G == 255 && c.B == 255 && c.A == 255 {
		return quotaMeterLight[i]
	}
	if c.A == 255 && ((c.R == 0x26 && c.G == 0x26 && c.B == 0x2b) || (c.R == 0x2d && c.G == 0x2d && c.B == 0x33)) {
		return quotaMeterDark[i]
	}
	if i == 2 {
		return brOaRed500
	}
	if i == 1 {
		return brOaYellow
	}
	return p.Foreground.Alpha(0.55)
}

func (a *App) quotaRow(c *ui.Context, p *theme.Palette, q *api.QuotaAccount) {
	g := &a.sb.quota
	small := func(text string, fg ui.Color) ui.Element {
		return ui.Text(c, text).FontSize(11).LineHeight(lhXs).TextColor(fg).MaxLines(1).Ellipsis("…")
	}
	row := ui.Column(c.Key("acct-" + q.ID)).Padding(6.5).Gap(3.25)
	row.Children(func() {
		ui.Row(c).Gap(6.5).AlignItems(ui.Center).Children(func() {
			quotaIcon(c, p, q, 14)
			who := q.Account
			if q.Label != "" {
				who = q.Label
			}
			if q.Plan != "" {
				who = strings.TrimPrefix(who+" · "+q.Plan, " · ")
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, q.Name).FontSize(textXs).FontWeight(600).LineHeight(lhXs).TextColor(p.PopoverForeground).MaxLines(1).Ellipsis("…").Tooltip(q.Name)
				if who != "" {
					small(who, p.SecondaryFg).Tooltip(who)
				}
			})
			if q.Balance != "" {
				small(q.Balance, p.PopoverForeground).FontWeight(500).MaxWidth(96).MinWidth(0).Shrink(1).Tooltip(q.Balance)
			}
			on := slices.Contains(g.pinned(), q.ID)
			if on || row.Hovered() {
				icon, label := sbIPin, i18n.T("sidebar.quota.pin", "Show in the sidebar")
				if on {
					icon, label = sbIPinFill, i18n.T("sidebar.quota.unpin", "Take out of the sidebar")
				}
				pb := ui.ButtonBase(c.Key("pin")).Size(19.5, 19.5).Shrink(0).Radius(radiusSm).Justify(ui.Center).AlignItems(ui.Center).Label(label).Tooltip(label)
				if pb.Hovered() {
					pb.Background(p.Muted)
				}
				pb.Children(func() { ui.Icon(c, icon).Size(11, 11).TextColor(p.SecondaryFg) })
				if pb.Clicked() {
					g.togglePin(q.ID)
				}
			}
		})
		group := ""
		for i, w := range quotaByGroup(q.Windows) {
			// The models a window is for stand once above their windows:
			// beside them there is only room for one of the two names.
			if w.Group != group {
				group = w.Group
				if group != "" {
					name := small(group, p.PopoverForeground).PaddingStart(20.5)
					if i > 0 {
						name.Margin(3.25, 0, 0, 0)
					}
				}
			}
			id := quotaWinID(w)
			w.Group = ""
			if w.Text != "" || w.Unlimited {
				ui.Row(c.Key(i)).Height(16.25).Gap(8).AlignItems(ui.Center).PaddingStart(20.5).Children(func() {
					small(gwQuotaWindowName(w), p.SecondaryFg).Grow(1).MinWidth(0)
					text := gwQuotaWindowLeft(w)
					if w.Text == "Reset passed; usage unknown" {
						text = i18n.T("sidebar.quota.resetUnknown", "Reset passed; usage unknown")
					}
					small(text, p.SecondaryFg).Shrink(1).MinWidth(0)
				})
				continue
			}
			// The whole line is the window's pin; its mark stands under the
			// account's own.
			on := slices.Contains(g.windows()[q.ID], id)
			icon, label := sbIPin, i18n.T("sidebar.quota.pin", "Show in the sidebar")
			if on {
				icon, label = sbIPinFill, i18n.T("sidebar.quota.unpin", "Take out of the sidebar")
			}
			line := ui.ButtonBase(c.Key(i)).Height(16.25).Gap(8).Justify(ui.Start).AlignItems(ui.Center).
				Label(gwQuotaWindowName(w) + ": " + label).Tooltip(label)
			if line.Clicked() {
				g.toggleWindow(q.ID, id)
			}
			name := p.SecondaryFg
			if line.Hovered() {
				name = p.PopoverForeground
			}
			line.Children(func() {
				ui.Row(c).Size(12.5, 14).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					if on || line.Hovered() {
						ui.Icon(c, icon).Size(10, 10).TextColor(p.SecondaryFg)
					}
				})
				left := max(0, min(100, 100-w.Used))
				ink := quotaMeterInk(p, left)
				windowName := gwQuotaWindowName(w)
				small(windowName, name).Width(quotaNameW).Shrink(1).MinWidth(0)
				ui.Row(c).Height(quotaTrackH).Grow(1).MinWidth(16).Radius(999).Background(p.Foreground.Alpha(0.08)).Clip().Children(func() {
					ui.Box(c).Height(quotaTrackH).Grow(float32(left / 100)).Background(ink)
					ui.Box(c).Height(quotaTrackH).Grow(float32(1 - left/100))
				})
				small(brOaPct(math.Round(left)), p.PopoverForeground).FontWeight(500).Width(quotaLeftW).Shrink(0).TextAlign(ui.End)
				reset, full := "", ""
				if w.ResetsAt != "" {
					now := time.Now()
					reset = brOaClT("resetsAt", "resets {{time}}", "time", quotaResetTime(w.ResetsAt, now))
					full = brOaClT("resetsAt", "resets {{time}}", "time", brOaResetTime(w.ResetsAt, now))
				}
				at := small(reset, p.SecondaryFg).Width(quotaResetW).Shrink(1).MinWidth(0).TextAlign(ui.End)
				if full != reset {
					at.Tooltip(full)
				}
			})
		}
		if q.AsOf != "" {
			small(gwQuotaT("asOf", "as of {{time}}", "time", brOaResetTime(q.AsOf, time.Now())), p.SecondaryFg).PaddingStart(20.5)
		}
	})
}
