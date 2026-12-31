package app

// Further logins of Claude Code and Codex (X: @denia37x): Settings →
// General → Agent accounts lists them, and a new chat's tool row picks the
// one it starts on. Each is a folder of its own on the computer the agents
// run on (the server's internal/herdr/accounts.go); the CLI signs in there
// itself. A computer that can't start an agent on one, or has an older
// Alma, shows none of this.

import (
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/herdr"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// hdsAccountsAnchor is the row's anchor, for search and the new chat's menu.
const hdsAccountsAnchor = "settings-general-agent-accounts"

// hdsAccountKinds is the agents that can have more than one login.
var hdsAccountKinds = []herdr.AgentKind{"claude", "codex"}

// ---- the new chat's chip ----

// accounts is the logins cr's agent can start on besides the default one.
func (cr *hdsCreating) accounts() []herdr.AgentAccount {
	if cr.store == nil || cr.ws.Machine != "" || !cr.lazy ||
		!strings.HasPrefix(cr.ws.ID, "hc:") && !strings.HasPrefix(cr.pane, "hc:") {
		return nil // another machine has its own; the herdr TUI can't start one
	}
	return cr.store.State().AccountsOf(cr.agent)
}

// Only the current running local store may edit the metadata. Never start a store here.
func (a *App) hdsAccountLiveStore() *herdr.Store {
	reg := a.rcRoot().hds.reg
	if reg == nil {
		return nil
	}
	st := reg.Running(herdr.LocalHostID)
	if st == nil || st.Backend == nil || st.Backend.HostID != herdr.LocalHostID {
		return nil
	}
	state := st.State()
	if !state.Connected || !state.Live {
		return nil
	}
	return st
}
func (cr *hdsCreating) accountHost() string {
	if cr.store == nil || cr.store.Backend == nil {
		return ""
	}
	host := cr.store.Backend.HostID
	if cr.host != "" && cr.host != host || cr.host == "" && host != herdr.LocalHostID {
		return ""
	}
	return host
}
func (a *App) hdsAccountPolicyFor(st *herdr.Store, kind herdr.AgentKind, rows []herdr.AgentAccount) (herdr.AccountPreferences, bool) {
	if st == nil || a.hdsAccountLiveStore() != st {
		return herdr.AccountPreferences{}, false
	}
	key, ok := herdr.AccountPreferencesKey(herdr.LocalHostID, kind)
	if !ok {
		return herdr.AccountPreferences{}, false
	}
	s := &a.rcRoot().hds.accounts
	if s.prefsStore != st {
		s.prefsStore, s.prefs = st, nil
	}
	return herdr.ReconcileAccountPreferences(herdr.LocalHostID, kind, rows, s.prefs[key])
}
func (a *App) hdsAccountKeep(st *herdr.Store, p herdr.AccountPreferences, order, paused []string) bool {
	if st == nil || a.hdsAccountLiveStore() != st || p.HostID != herdr.LocalHostID {
		return false
	}
	s := &a.rcRoot().hds.accounts
	if s.prefsStore != st {
		return false
	}
	key, ok := herdr.AccountPreferencesKey(p.HostID, p.Agent)
	if !ok {
		return false
	}
	next, ok := herdr.UpdateAccountPreferences(p, order, paused)
	if !ok {
		return false
	}
	if s.prefs == nil {
		s.prefs = map[string]herdr.AccountPreferences{}
	}
	s.prefs[key] = next
	return true
}
func (a *App) hdsAccountApplyPolicy(cr *hdsCreating) {
	wasKnown := cr.accountPolicyKnown
	cr.accountPolicy, cr.accountPolicyKnown = herdr.AccountPreferences{}, false
	if cr.accountHost() != herdr.LocalHostID {
		cr.accountPolicyStale = cr.accountManualPaused != "" || wasKnown || cr.accountPolicyStale
		if cr.accountManualPaused != "" {
			cr.accountManualStore = nil
		}
		return
	}
	if st := a.hdsAccountLiveStore(); st == nil || st != cr.store {
		cr.accountPolicyStale = cr.accountPolicyStale || wasKnown || cr.accountManualPaused != "" || len(a.rcRoot().hds.accounts.prefs) > 0
		if cr.accountManualPaused != "" {
			cr.accountManualStore = nil
		}
		return
	}
	cr.accountPolicy, cr.accountPolicyKnown = a.hdsAccountPolicyFor(cr.store, cr.agent, cr.accounts())
	cr.accountPolicyStale = !cr.accountPolicyKnown && (wasKnown || cr.accountPolicyStale || cr.accountManualPaused != "" || len(a.rcRoot().hds.accounts.prefs) > 0)
}

// Resolve once and carry that ID across the launch boundary. If the host
// removes it afterward, the existing server rejects the explicit ID.
func (a *App) hdsResolveAccount(cr *hdsCreating) (string, bool) {
	a.hdsAccountApplyPolicy(cr)
	resolved := cr.accountID()
	return resolved, hdsAccountStartAllowed(cr.account, resolved, cr.accountManualPaused, cr.accountPolicyKnown, cr.accountPolicyStale)
}

func hdsAccountStartAllowed(id, resolved, manual string, known, stale bool) bool {
	if manual != "" && id == "" {
		return false
	}
	if id != "" && (known || stale || manual != "") {
		return resolved == id
	}
	return true
}
func hdsAccountChoiceAllowed(id, scope, manual string, sameConnection, known, stale, found, paused bool) bool {
	if id == "" || scope == "" || stale || !found {
		return false
	}
	if manual != "" {
		return known && sameConnection && manual == scope
	}
	return !paused
}
func (cr *hdsCreating) accountScope(id string) string {
	if host := cr.accountHost(); host != "" {
		return host + "\x00" + string(cr.agent) + "\x00" + id
	}
	return ""
}
func (cr *hdsCreating) accountID() string {
	found := slices.ContainsFunc(cr.accounts(), func(x herdr.AgentAccount) bool { return x.ID == cr.account })
	if hdsAccountChoiceAllowed(cr.account, cr.accountScope(cr.account), cr.accountManualPaused, cr.accountManualStore == cr.store, cr.accountPolicyKnown, cr.accountPolicyStale, found, cr.accountPolicyKnown && cr.accountPolicy.IsPaused(cr.account)) {
		return cr.account
	}
	return ""
}
func hdsAccountLabel(name string, paused bool) string {
	if paused {
		return i18n.T("herdr.launch.pausedAccount", "{{name}} · paused locally", "name", name)
	}
	return name
}

func hdsRememberAccount(agent herdr.AgentKind, id string) {
	var pref hdsLaunchPref
	artPrefGet(hdsLaunchPrefKey(agent), &pref)
	pref.Account = id
	artPrefSet(hdsLaunchPrefKey(agent), pref)
}

// Restore before model discovery, which runs before the chip is drawn.
func (cr *hdsCreating) restoreAccount() {
	if !cr.accountRestored {
		cr.accountRestored = true
		var pref hdsLaunchPref
		if cr.accountHost() == herdr.LocalHostID && !cr.accountPolicyStale && artPrefGet(hdsLaunchPrefKey(cr.agent), &pref) {
			if !cr.accountPolicyKnown || !cr.accountPolicy.IsPaused(pref.Account) {
				cr.account = pref.Account
			}
		}
	}
}

// A failed retry must expose account selection even while its prompt is queued.
func (cr *hdsCreating) accountPickerAvailable() bool {
	return cr.pending == "" || (!cr.busy && cr.accountRejected)
}

func (cr *hdsCreating) hdsAccountSelectionMade() {
	if cr.pending != "" && cr.accountRejected {
		// Keep the failure card and its explicit retry buttons visible.
		cr.err = i18n.T("herdr.launch.pendingRetryRequired", "Retry the queued message before sending another.")
		return
	}
	cr.err = ""
	cr.accountRejected = false
}

// hdsAccountChip picks the login a new chat starts on; nothing while the
// agent has only the default one.
func (a *App) hdsAccountChip(c *ui.Context, p *theme.Palette, cr *hdsCreating) {
	a.hdsAccountApplyPolicy(cr)
	list := cr.accounts()
	if cr.accountPolicyKnown {
		if order := cr.accountPolicy.Ordered(list); order != nil {
			list = order
		}
	}
	if len(list) == 0 && cr.accountManualPaused == "" && !cr.accountPolicyStale && !(cr.accountPolicyKnown && cr.account != "") {
		cr.accountPop.open = false
		return
	}
	cr.restoreAccount()
	T := i18n.T
	id, name := cr.accountID(), T("herdr.launch.defaultAccount", "Default account")
	for _, x := range list {
		if x.ID == id {
			name = hdsAccountLabel(x.Name, cr.accountPolicyKnown && cr.accountPolicy.IsPaused(x.ID))
		}
	}
	needsChoice := !hdsAccountStartAllowed(cr.account, id, cr.accountManualPaused, cr.accountPolicyKnown, cr.accountPolicyStale)
	if needsChoice {
		name = T("herdr.launch.chooseAccount", "Choose account")
	}
	pop := &cr.accountPop
	if cr.busy {
		pop.open = false
	}
	b := hdsLaunchChip(c, p, "account", name, T("herdr.launch.accountTitle", "Account to start on"), pop.open, id != "", cr.busy, nil)
	if b.Clicked() && !cr.busy {
		pop.open = !pop.open
	}
	pop.top = true
	a.cmpCard(c, p, b, pop, 220, 6, func(_ ui.Element) {
		ui.Column(c.Key("accounts")).Padding(4).Gap(1).Children(func() {
			row := func(key, label string, on bool, fg ui.Color) bool {
				it := ui.ButtonBase(c.Key(key)).FillWidth().Height(30).Padding(0, 8).Gap(8).Radius(7).AlignItems(ui.Center).Label(label)
				if it.Hovered() {
					it.Background(hoverFill(p))
				}
				it.Children(func() {
					ui.Text(c, label).FontSize(textSm).LineHeight(lhSm).TextColor(fg).SingleLine().Ellipsis("…").Grow(1).Shrink(1).MinWidth(0)
					op := float32(0)
					if on {
						op = 1
					}
					ui.Icon(c, siChCheck).Size(13, 13).Shrink(0).TextColor(p.Foreground).Opacity(op)
				})
				return it.Clicked()
			}
			pick := func(to string, paused bool) {
				pop.open = false
				if cr.agent == "codex" && (cr.account != to || cr.accountPolicyStale || cr.accountManualPaused != "" && cr.accountManualStore != cr.store) {
					cr.launch = nil
				}
				cr.account, cr.accountManualPaused = to, ""
				cr.accountManualStore = nil
				cr.accountRestored = true
				if paused {
					cr.accountManualPaused = cr.accountScope(to)
					cr.accountManualStore = cr.store
				} else if cr.accountHost() == herdr.LocalHostID && !cr.accountPolicyStale {
					hdsRememberAccount(cr.agent, to)
				}
				cr.hdsAccountSelectionMade()
			}
			if row("default", T("herdr.launch.defaultAccount", "Default account"), id == "" && !needsChoice, p.Foreground) {
				pick("", false)
			}
			for _, x := range list {
				if cr.accountPolicyStale {
					continue
				}
				paused := cr.accountPolicyKnown && cr.accountPolicy.IsPaused(x.ID)
				if row("a-"+x.ID, hdsAccountLabel(x.Name, paused), id == x.ID, p.Foreground) {
					pick(x.ID, paused)
				}
			}
			ui.Row(c.Key("sep")).FillWidth().Padding(3, 4).Children(func() {
				ui.Box(c).Grow(1).Height(1).Background(p.Border.Alpha(.6))
			})
			if row("manage", T("herdr.launch.manageAccounts", "Manage accounts…"), false, p.MutedForeground) {
				pop.open = false
				a.showSettings("general", hdsAccountsAnchor)
			}
		})
	})
}

// hdcAccountName says which login a chat is on, when not the default one.
func hdcAccountName(c *ui.Context, p *theme.Palette, x herdr.AgentAccount) {
	if x.Name == "" {
		return
	}
	ui.Text(c.Key("account"), x.Name).FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground).
		SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).MaxWidth(140).Margin(0, 6.5).
		Tooltip(i18n.T("herdr.launch.accountOf", "Account: {{name}}", "name", x.Name))
}

// ---- Settings → General → Agent accounts ----

// hdsAccounts is what the settings row knows of the computer's.
type hdsAccounts struct {
	of         *api.Client // whose
	got        api.AgentAccounts
	known      bool
	asked      time.Time
	asking     bool
	failed     bool
	askSeq     uint64
	knownStore *herdr.Store
	prefsStore *herdr.Store
	prefs      map[string]herdr.AccountPreferences

	// The Add dialog, or with edit the rename one.
	open     bool
	pres     presence
	edit     string
	agent    string
	name     string
	dir      string
	advanced bool
	busy     bool
	err      string

	removing   bool
	removePres presence
	remove     api.AgentAccount
}

// hdsAccountsAsk reads them, at most every 30 s while Settings shows them.
func (a *App) hdsAccountsAsk(now bool) {
	s := &a.hds.accounts
	if s.of != a.client { // another computer's settings
		s.of, s.got, s.known, s.asked, s.asking = a.client, api.AgentAccounts{}, false, time.Time{}, false
		s.open, s.removing, s.failed = false, false, false
		s.knownStore = nil
		s.askSeq++
	}
	if a.client == nil || s.asking || !now && time.Since(s.asked) < 30*time.Second {
		return
	}
	s.asking, s.asked = true, time.Now()
	s.askSeq++
	seq := s.askSeq
	client := a.client
	var askedStore *herdr.Store
	if !a.rcRemote() && !client.Remote {
		askedStore = a.hdsAccountLiveStore()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		got, err := client.AgentAccounts(ctx)
		if e := (*api.Error)(nil); err != nil && !(errors.As(err, &e) && e.Status == http.StatusNotFound) {
			log.Printf("agent accounts: %v", err)
		}
		a.update(func() {
			if s.of != client || s.askSeq != seq {
				return
			}
			s.asking, s.failed = false, err != nil
			if err == nil {
				s.got, s.known, s.knownStore = got, true, askedStore
			}
		})
	}()
}

// hdsAccountsSetting draws the row and its dialogs.
func (a *App) hdsAccountsSetting(c *ui.Context, p *theme.Palette) {
	a.hdsAccountsAsk(false)
	s := &a.hds.accounts
	if sCap == nil {
		if !s.known || s.got.Off {
			return
		}
		if lines := hdsVersionLines(a.hds.versions.list); len(s.got.Accounts) == 0 && len(lines) > 0 &&
			!slices.ContainsFunc(lines, func(l hdsAgentsLine) bool { return l.installed && slices.Contains(hdsAccountKinds, l.kind) }) {
			return // neither is there
		}
	}
	T := i18n.T
	row := sRowSpec{
		title: T("settings.general.agentAccounts", "Agent accounts"),
		control: func() {
			if sButton(c.Key("add-account"), p, btnOutlineSm, T("settings.general.addAccount", "Add account…"), false).Clicked() {
				s.open, s.edit, s.name, s.dir, s.err, s.advanced = true, "", "", "", "", false
				if s.agent == "" {
					s.agent = string(hdsAccountKinds[0])
				}
			}
		},
	}
	if len(s.got.Accounts) > 0 {
		row.below = func() { a.hdsAccountsList(c, p) }
	}
	a2Mark(c, p, hdsAccountsAnchor, sRowOf(c.Key("agent-accounts"), p, row))
	if sCap == nil {
		a.hdsAccountDialog(c, p)
		a.hdsAccountRemoveDialog(c, p)
	}
}

func (a *App) hdsSettingsAccountStore(s *hdsAccounts) *herdr.Store {
	if a.rcRemote() || a.client == nil || a.client.Remote || s.of != a.client || !s.known || s.failed || s.got.Off {
		return nil
	}
	st := a.hdsAccountLiveStore()
	if st == nil || st != s.knownStore {
		s.knownStore = nil
		return nil
	}
	if s.asking || time.Since(s.asked) > 30*time.Second {
		return nil
	}
	return st
}

type hdsAccountDrag struct {
	store *herdr.Store
	agent herdr.AgentKind
	id    string
}

func hdsAccountRows(all []api.AgentAccount, agent herdr.AgentKind) []herdr.AgentAccount {
	var out []herdr.AgentAccount
	for _, x := range all {
		if x.Agent == string(agent) {
			out = append(out, herdr.AgentAccount{ID: x.ID, Name: x.Name, Agent: x.Agent})
		}
	}
	return out
}
func (a *App) hdsMoveAccount(s *hdsAccounts, st *herdr.Store, agent herdr.AgentKind, from, to string) {
	if st == nil || a.hdsSettingsAccountStore(s) != st {
		return
	}
	pref, ok := a.hdsAccountPolicyFor(st, agent, hdsAccountRows(s.got.Accounts, agent))
	if !ok || len(pref.OrderedIDs) < 2 {
		return
	}
	i, j := slices.Index(pref.OrderedIDs, from), slices.Index(pref.OrderedIDs, to)
	if i < 0 || j < 0 || i == j {
		return
	}
	ids := slices.Clone(pref.OrderedIDs)
	ids = slices.Insert(slices.Delete(ids, i, i+1), j, from)
	a.hdsAccountKeep(st, pref, ids, pref.PausedIDs)
}
func (a *App) hdsToggleAccountPause(s *hdsAccounts, st *herdr.Store, agent herdr.AgentKind, id string) {
	if st == nil || a.hdsSettingsAccountStore(s) != st {
		return
	}
	pref, ok := a.hdsAccountPolicyFor(st, agent, hdsAccountRows(s.got.Accounts, agent))
	if !ok || !slices.Contains(pref.OrderedIDs, id) {
		return
	}
	paused := slices.Clone(pref.PausedIDs)
	if i := slices.Index(paused, id); i >= 0 {
		paused = slices.Delete(paused, i, i+1)
	} else {
		paused = append(paused, id)
	}
	a.hdsAccountKeep(st, pref, pref.OrderedIDs, paused)
}
func (a *App) hdsAccountsList(c *ui.Context, p *theme.Palette) {
	s, T := &a.hds.accounts, i18n.T
	st := a.hdsSettingsAccountStore(s)
	all := slices.Clone(s.got.Accounts)
	prefs := map[string]herdr.AccountPreferences{}
	if st != nil && sCap == nil {
		for _, agent := range hdsAccountKinds {
			pref, ok := a.hdsAccountPolicyFor(st, agent, hdsAccountRows(all, agent))
			if !ok {
				continue
			}
			prefs[string(agent)] = pref
			byID := map[string]api.AgentAccount{}
			for _, x := range all {
				if x.Agent == string(agent) {
					byID[x.ID] = x
				}
			}
			j := 0
			for i, x := range all {
				if x.Agent == string(agent) {
					all[i] = byID[pref.OrderedIDs[j]]
					j++
				}
			}
		}
	}
	ui.Column(c.Key("hds-accounts")).Children(func() {
		if sCap == nil {
			hint := T("settings.general.accountPriorityLocal", "Priority and pause apply only to this controller session. Manual selection is available; no automatic switching.")
			if st == nil {
				hint = T("settings.general.accountPriorityOffline", "Priority controls require the connected local computer in this preview.")
			}
			ui.Text(c, hint).FontSize(textXs).TextColor(p.MutedForeground).TextAlign(ui.Start)
		}
		for _, x := range all {
			agent := herdr.AgentKind(x.Agent)
			pref, eligible := prefs[x.Agent]
			rank := slices.Index(pref.OrderedIDs, x.ID)
			editable := eligible && rank >= 0 && !s.busy && !s.open && !s.removing
			reorder := editable && len(pref.OrderedIDs) >= 2
			row := ui.Row(c.Key("hds-account-" + x.Agent + "-" + x.ID)).MinHeight(30).AlignItems(ui.Center).Gap(8.125)
			row.Children(func() {
				if reorder {
					label := T("settings.general.accountPriorityDrag", "Drag to set {{name}} priority", "name", x.Name)
					grip := ui.ButtonBase(c.Key("priority-grip")).Size(22, 24).Cursor(ui.CursorGrab).Label(label).Tooltip(label).Justify(ui.Center).AlignItems(ui.Center).Drag(hdsAccountDrag{st, agent, x.ID})
					grip.Children(func() { ui.Icon(c, siPromptsGripVertical).Size(14, 14).TextColor(p.MutedForeground) })
				}
				hdsAgentMark(c, p, x.Agent, false, false)
				ui.Text(c, hdsAccountLabel(x.Name, eligible && pref.IsPaused(x.ID))).Grow(1).Shrink(1).MinWidth(0).FontSize(textSm).LineHeight(lhSm).TextColor(p.Foreground).TextAlign(ui.Start).MaxLines(1).Ellipsis("…").Tooltip(x.Dir)
				who := x.Email
				if !x.SignedIn {
					who = T("settings.general.accountSignsIn", "Signs in with its first chat")
				}
				if who != "" {
					ui.Text(c, who).Shrink(1).MinWidth(0).FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground).SingleLine().Ellipsis("…")
				}
				ui.Row(c.Key("do")).Gap(1.625).Shrink(0).Children(func() {
					if reorder && rank > 0 && sIconButton(c.Key("priority-up"), p, siChevronUp, T("settings.general.accountPriorityUp", "Move {{name}} up", "name", x.Name), 24, 24).Clicked() {
						a.hdsMoveAccount(s, st, agent, x.ID, pref.OrderedIDs[rank-1])
					}
					if reorder && rank+1 < len(pref.OrderedIDs) && sIconButton(c.Key("priority-down"), p, siChevronDown, T("settings.general.accountPriorityDown", "Move {{name}} down", "name", x.Name), 24, 24).Clicked() {
						a.hdsMoveAccount(s, st, agent, x.ID, pref.OrderedIDs[rank+1])
					}
					if editable {
						label := T("settings.general.accountPauseLocal", "Pause locally")
						if pref.IsPaused(x.ID) {
							label = T("settings.general.accountUnpauseLocal", "Unpause locally")
						}
						if sButton(c.Key("priority-pause"), p, btnOutlineSm, label, false).Clicked() {
							a.hdsToggleAccountPause(s, st, agent, x.ID)
						}
					}
					if sIconButton(c, p, hdsIPencil, T("settings.general.renameAccount", "Rename account"), 24, 24).Clicked() {
						s.open, s.edit, s.agent, s.name, s.dir, s.err = true, x.ID, x.Agent, x.Name, x.Dir, ""
					}
					if sIconButton(c, p, hdsITrash2, T("settings.general.removeAccount", "Remove account"), 24, 24).Clicked() {
						s.removing, s.remove = true, x
					}
				})
			})
			if reorder {
				if d, ok := ui.Drop[hdsAccountDrag](row); ok && d.store == st && d.agent == agent {
					a.hdsMoveAccount(s, st, agent, d.id, x.ID)
				}
			}
		}
	})
}

// hdsAccountWhy words a refusal.
func hdsAccountWhy(err error) string {
	var e *api.AccountError
	if errors.As(err, &e) {
		switch e.Code {
		case "account_taken":
			return i18n.T("settings.general.accountTaken", "That folder is already another account's.")
		case "account_folder":
			return i18n.T("settings.general.accountFolder", "That folder can't be used. Give the full path of a folder just for this account.")
		}
	}
	return err.Error()
}

func (a *App) hdsAccountDialog(c *ui.Context, p *theme.Palette) {
	s, T := &a.hds.accounts, i18n.T
	cancel := func() {
		if !s.busy {
			s.open = false
		}
	}
	save := func() {
		name, client := strings.TrimSpace(s.name), a.client
		if name == "" || s.busy || !s.open || client == nil {
			return
		}
		edit, agent, dir := s.edit, s.agent, strings.TrimSpace(s.dir)
		s.busy, s.err = true, ""
		go func() {
			ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
			defer stop()
			var err error
			if edit != "" {
				_, err = client.RenameAgentAccount(ctx, edit, name)
			} else {
				_, err = client.AddAgentAccount(ctx, agent, name, dir)
			}
			a.update(func() {
				s.busy = false
				if s.of != client {
					return
				}
				if err != nil {
					s.err = hdsAccountWhy(err)
					return
				}
				s.open, s.asking = false, false
				a.hdsAccountsAsk(true)
			})
		}()
	}
	title, do := T("settings.general.addAccountTitle", "Add an account"), T("herdr.add.add", "Add")
	if s.edit != "" {
		title, do = T("settings.general.renameAccount", "Rename account"), T("common.save", "Save")
	}
	label := func(t string) { g4Text(c, t, textXs, 13, 500, p.Foreground) }
	msgDialog(c, p, "hds-account", &s.pres, s.open, cancel, 400, func() {
		g4DlgHeader(c, p, title, "")
		ui.Column(c).Gap(11.375).Padding(sgStep6, sgStep16).Children(func() {
			if s.edit == "" {
				ui.Row(c.Key("agents")).Gap(4.875).Children(func() {
					for _, k := range hdsAccountKinds {
						if hdsChip(c, p, "agent:"+string(k), herdr.ChatPane{Agent: string(k)}.AgentName(), s.agent == string(k)).Clicked() && s.agent != string(k) {
							s.agent, s.err = string(k), ""
						}
					}
				})
			}
			ui.Column(c.Key("name")).Gap(4.875).Children(func() {
				label(T("herdr.add.name", "Name"))
				in := g3Input(c.Key("in"), p, &s.name, T("settings.general.accountNamePlaceholder", "Work"))
				if r := []rune(s.name); len(r) > 40 {
					s.name = string(r[:40])
				}
				if s.pres.entering {
					in.Focus()
				}
				if in.Submitted() {
					save()
				}
			})
			if s.edit == "" {
				a.hdsAccountFolder(c, p, label, save)
			}
			if s.err != "" {
				g4Xs(c, s.err, p.Destructive).TextAlign(ui.Start)
			}
		})
		g4DlgFooter(c, func() {
			if g4Btn(c, p, g4B{v: g4Outline, label: T("common.cancel", "Cancel"), disabled: s.busy}).Clicked() {
				cancel()
			}
			if g4Btn(c, p, g4B{v: g4Primary, label: do, disabled: s.busy || strings.TrimSpace(s.name) == ""}).Clicked() {
				save()
			}
		})
	})
}

// hdsAccountFolder is the Add dialog's Advanced: the folder. Empty makes
// one; the ones offered already hold a login.
func (a *App) hdsAccountFolder(c *ui.Context, p *theme.Palette, label func(string), save func()) {
	s, T := &a.hds.accounts, i18n.T
	var found []api.AgentAccount
	for _, x := range s.got.Found {
		if x.Agent == s.agent {
			found = append(found, x)
		}
	}
	if len(found) > 0 {
		ui.Column(c.Key("found")).Gap(4.875).Children(func() {
			label(T("settings.general.accountsFound", "Already signed in on this computer"))
			ui.Row(c.Key("chips")).Gap(4.875).Wrap().Children(func() {
				for _, x := range found {
					on := s.dir == x.Dir
					if !hdsChip(c, p, "found:"+x.Dir, x.Name, on).Clicked() {
						continue
					}
					s.err = ""
					if on {
						s.dir = ""
						continue
					}
					if n := strings.TrimSpace(s.name); n == "" || slices.ContainsFunc(found, func(y api.AgentAccount) bool { return y.Name == n }) {
						s.name = x.Name
					}
					s.dir = x.Dir
				}
			})
		})
	}
	ui.Column(c.Key("advanced")).Gap(6.5).Children(func() {
		b := ui.ButtonBase(c.Key("toggle")).Gap(4.875).AlignItems(ui.Center).AlignSelf(ui.Start).Label(T("settings.advanced.title", "Advanced"))
		fg := p.MutedForeground
		if b.Hovered() || s.advanced {
			fg = p.Foreground
		}
		deg := float32(-90)
		if s.advanced {
			deg = 0
		}
		deg = b.AnimateWith(advChevKey{}, deg, hoverDuration, a2PulseEase)
		b.Children(func() {
			ui.Icon(c, siChevronDown).Size(11.375, 11.375).TextColor(fg).Rotate(deg)
			ui.Text(c, T("settings.advanced.title", "Advanced")).FontSize(textXs).LineHeight(lhXs).TextColor(fg)
		})
		if b.Clicked() {
			s.advanced = !s.advanced
		}
		if s.advanced {
			ui.Column(c.Key("folder")).Gap(4.875).Children(func() {
				label(T("settings.general.accountDir", "Folder"))
				ph := "~/." + s.agent + "-work"
				in := g3Input(c.Key("in"), p, &s.dir, ph)
				in.Font(theme.FontMono).FontSize(textXs)
				if in.Changed() {
					s.err = ""
				}
				if in.Submitted() {
					save()
				}
			})
		}
	})
}

func (a *App) hdsAccountRemoveDialog(c *ui.Context, p *theme.Palette) {
	s, T := &a.hds.accounts, i18n.T
	cancel := func() { s.removing = false }
	g3AlertDialog(c, p, "hds-account-remove", &s.removePres, s.removing, cancel,
		T("settings.general.removeAccountTitle", "Remove {{name}}?", "name", s.remove.Name),
		T("settings.general.removeAccountDescription", "Its folder stays on the computer, with its login and chats."), func() {
			if g3AlertButton(c.Key("cancel"), p, false, T("common.cancel", "Cancel")).Clicked() && s.removing {
				cancel()
			}
			if g3AlertButton(c.Key("ok"), p, true, T("common.remove", "Remove")).Clicked() && s.removing {
				s.removing = false
				id, client := s.remove.ID, a.client
				if client == nil {
					return
				}
				go func() {
					ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
					defer stop()
					err := client.RemoveAgentAccount(ctx, id)
					a.update(func() {
						if err != nil {
							a.pushToast(toastError, hdsAccountWhy(err), "")
						}
						s.asking = false
						a.hdsAccountsAsk(true)
					})
				}()
			}
		})
}
