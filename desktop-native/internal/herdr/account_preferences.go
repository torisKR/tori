package herdr

import "slices"

// AccountPreferences contains controller-local display metadata for registered
// accounts, not authentication, quota, or launch authority. Its scope must be
// the verified Registry host ID (not a name/address) and the current provider.
// The default provider login has no registered account ID and is not included.
// This value can be stored in memory by the controller only; it has no I/O.
type AccountPreferences struct {
	HostID     string    `json:"hostId"`
	Agent      AgentKind `json:"agent"`
	OrderedIDs []string  `json:"orderedIds"`
	PausedIDs  []string  `json:"pausedIds"`
}

const maxAccountPreferenceRows = 256

// AccountPreferencesKey makes a controller-local map key for a verified host.
// The native registry uses LocalHostID or a 16-character lower hexadecimal
// pairing-derived ID (hoHostID). No UI label, URL or remote path belongs here.
func AccountPreferencesKey(hostID string, agent AgentKind) (string, bool) {
	if agent != "claude" && agent != "codex" {
		return "", false
	}
	if hostID != LocalHostID {
		if len(hostID) != 16 {
			return "", false
		}
		for _, c := range []byte(hostID) {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return "", false
			}
		}
	}
	return "tori.account.preferences.v1." + hostID + "." + string(agent), true
}

// The account store issues hex IDs. Accept other bounded ASCII opaque IDs for
// forward-compatible registries, never empty, control characters, or paths.
func validAccountPreferenceID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, c := range []byte(id) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func accountPreferenceIDs(ids []string) (map[string]bool, bool) {
	if len(ids) > maxAccountPreferenceRows {
		return nil, false
	}
	have := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !validAccountPreferenceID(id) || have[id] {
			return nil, false
		}
		have[id] = true
	}
	return have, true
}

func accountPreferenceInventory(agent AgentKind, rows []AgentAccount) (map[string]AgentAccount, bool) {
	if len(rows) > maxAccountPreferenceRows {
		return nil, false
	}
	out := make(map[string]AgentAccount, len(rows))
	for _, a := range rows {
		if !validAccountPreferenceID(a.ID) || a.Agent != string(agent) {
			return nil, false
		}
		if _, exists := out[a.ID]; exists {
			return nil, false
		}
		out[a.ID] = a
	}
	return out, true
}

func checkedAccountPreferences(p AccountPreferences) (map[string]bool, map[string]bool, bool) {
	if _, ok := AccountPreferencesKey(p.HostID, p.Agent); !ok {
		return nil, nil, false
	}
	all, ok := accountPreferenceIDs(p.OrderedIDs)
	if !ok {
		return nil, nil, false
	}
	paused, ok := accountPreferenceIDs(p.PausedIDs)
	if !ok {
		return nil, nil, false
	}
	for id := range paused {
		if !all[id] {
			return nil, nil, false
		}
	}
	return all, paused, true
}

// ReconcileAccountPreferences uses only the current verified registered rows
// for this provider. A stale saved ID is dropped; newly registered IDs append
// in the supplied order. Duplicate/malformed records or mismatched scopes are
// rejected; a wholly empty previous value means this scope has no preferences
// yet. Neither the previous value nor the input inventory is mutated.
func ReconcileAccountPreferences(hostID string, agent AgentKind, current []AgentAccount, saved AccountPreferences) (AccountPreferences, bool) {
	if _, ok := AccountPreferencesKey(hostID, agent); !ok {
		return AccountPreferences{}, false
	}
	rows, ok := accountPreferenceInventory(agent, current)
	if !ok {
		return AccountPreferences{}, false
	}
	previousPaused := map[string]bool{}
	if saved.HostID != "" || saved.Agent != "" || len(saved.OrderedIDs) != 0 || len(saved.PausedIDs) != 0 {
		if saved.HostID != hostID || saved.Agent != agent {
			return AccountPreferences{}, false
		}
		_, paused, ok := checkedAccountPreferences(saved)
		if !ok {
			return AccountPreferences{}, false
		}
		previousPaused = paused
	}
	p := AccountPreferences{HostID: hostID, Agent: agent}
	seen := make(map[string]bool, len(current))
	appendID := func(id string) {
		p.OrderedIDs = append(p.OrderedIDs, id)
		seen[id] = true
		if previousPaused[id] {
			p.PausedIDs = append(p.PausedIDs, id)
		}
	}
	for _, id := range saved.OrderedIDs {
		if _, ok := rows[id]; ok {
			appendID(id)
		}
	}
	for _, a := range current {
		if !seen[a.ID] {
			appendID(a.ID)
		}
	}
	return p, true
}

// UpdateAccountPreferences applies an explicit user action to the reconciled
// scope. The requested order must be an exact permutation, and paused IDs a
// unique subset. The caller must reconcile from its current verified inventory
// first; these preferences never make a stale account launchable.
func UpdateAccountPreferences(current AccountPreferences, orderedIDs, pausedIDs []string) (AccountPreferences, bool) {
	old, _, ok := checkedAccountPreferences(current)
	if !ok {
		return AccountPreferences{}, false
	}
	next, ok := accountPreferenceIDs(orderedIDs)
	if !ok || len(old) != len(next) {
		return AccountPreferences{}, false
	}
	for id := range next {
		if !old[id] {
			return AccountPreferences{}, false
		}
	}
	pause, ok := accountPreferenceIDs(pausedIDs)
	if !ok {
		return AccountPreferences{}, false
	}
	for id := range pause {
		if !next[id] {
			return AccountPreferences{}, false
		}
	}
	p := AccountPreferences{HostID: current.HostID, Agent: current.Agent, OrderedIDs: slices.Clone(orderedIDs)}
	for _, id := range orderedIDs {
		if pause[id] {
			p.PausedIDs = append(p.PausedIDs, id)
		}
	}
	return p, true
}

// IsPaused describes a user preference only, not a provider quota or login.
func (p AccountPreferences) IsPaused(id string) bool { return slices.Contains(p.PausedIDs, id) }

// AllowsRemembered is false for an unknown or paused registered account. A
// caller must independently preserve explicit manual choices and resume/launch
// authorization; this is not an automatic account selection policy.
func (p AccountPreferences) AllowsRemembered(id string) bool {
	all, paused, ok := checkedAccountPreferences(p)
	return ok && all[id] && !paused[id]
}

// Ordered returns a fresh display list, retaining paused rows so they can be
// selected manually. A changed or invalid inventory returns nil; the caller
// must reconcile again, rather than treating a preference as proof of identity.
func (p AccountPreferences) Ordered(accounts []AgentAccount) []AgentAccount {
	all, _, ok := checkedAccountPreferences(p)
	if !ok {
		return nil
	}
	rows, ok := accountPreferenceInventory(p.Agent, accounts)
	if !ok || len(rows) != len(all) {
		return nil
	}
	out := make([]AgentAccount, 0, len(rows))
	for _, id := range p.OrderedIDs {
		a, ok := rows[id]
		if !ok {
			return nil
		}
		out = append(out, a)
	}
	return out
}
