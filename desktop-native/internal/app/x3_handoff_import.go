package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Historical Alma remote-handoff migration parser retained for the upstream
// synthetic tests and source provenance. Tori does not invoke this automatic
// migration to load Alma's pairing links or open their safeStorage seals.

const (
	// x3ElectronHostsFile is Electron's list (main.ts getRemoteHostStore).
	x3ElectronHostsFile = "remote-handoff-hosts.json"
	// x3ImportedMark, next to the native list, says the import ran.
	x3ImportedMark = "remote-handoff-hosts-electron-imported"
)

// x3ElectronUserData is the historical Electron Alma data path, retained
// for source provenance. No production caller should use this helper.
func x3ElectronUserData() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "alma")
}

// x3ImportElectronHosts imports electronDir's list into s once. unsealer
// gives the function that opens one sealed link (safeStorage.decryptString
// of its base64). Nothing is marked done while the native store can't seal,
// so a later run tries again; a link that won't open is skipped.
func x3ImportElectronHosts(s *hoStore, electronDir string, unsealer func(dir string) (func(string) (string, error), error)) error {
	mark := filepath.Join(filepath.Dir(s.path), x3ImportedMark)
	if _, err := os.Stat(mark); err == nil {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(electronDir, x3ElectronHostsFile))
	if err != nil || len(b) == 0 {
		return nil // nothing saved by Electron (yet)
	}
	if filepath.Clean(filepath.Join(electronDir, x3ElectronHostsFile)) == filepath.Clean(s.path) {
		return nil
	}
	var raw []json.RawMessage
	if json.Unmarshal(b, &raw) != nil {
		return x3WriteMark(mark) // corrupt: RemoteHostStore.load reads it as empty
	}
	var theirs []hoHost
	for _, r := range raw {
		var h struct {
			ID, Label, Sealed *string
			RelayHost         string
			SavedAt           string
			LastOpenedAt      *string
		}
		if json.Unmarshal(r, &h) != nil || h.ID == nil || h.Sealed == nil || h.Label == nil {
			continue
		}
		theirs = append(theirs, hoHost{ID: *h.ID, Label: *h.Label, Sealed: *h.Sealed, RelayHost: h.RelayHost, SavedAt: h.SavedAt, LastOpenedAt: h.LastOpenedAt})
	}
	if len(theirs) == 0 {
		return x3WriteMark(mark)
	}
	if !s.sealer.available() {
		return errors.New("no OS-level encryption to keep the hosts")
	}
	unseal, err := unsealer(electronDir)
	if err != nil {
		// The key is gone or the user refused it: the links can't come over.
		_ = x3WriteMark(mark)
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	hosts := s.load()
	have := map[string]bool{}
	for _, h := range hosts {
		have[h.ID] = true
	}
	added := 0
	for _, h := range theirs {
		if have[h.ID] || len(hosts) >= hoMaxHosts {
			continue
		}
		link, err := unseal(h.Sealed)
		if err != nil {
			continue
		}
		if _, ok := hoParsePairing(link); !ok {
			continue
		}
		sealed, err := s.sealer.seal(link)
		if err != nil {
			return err
		}
		h.Sealed = sealed
		if h.SavedAt == "" {
			h.SavedAt = hoStamp(s.now())
		}
		h.Label = hoTruncate(h.Label, hoMaxLabel)
		hosts = append(hosts, h)
		have[h.ID] = true
		added++
	}
	if added > 0 {
		if err := s.save(hosts); err != nil {
			return err
		}
	}
	return x3WriteMark(mark)
}

func x3WriteMark(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, nil, 0o600)
}
