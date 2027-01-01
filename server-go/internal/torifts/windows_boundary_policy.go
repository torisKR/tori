package torifts

import (
	"strings"
	"unicode/utf8"
)

// Windows ownership evidence is only a precursor: it never issues a
// bootstrap lease. Even all true metadata fields remain non-authorizing.
type WindowsFreshBoundary struct {
	OwnerAndProtectedACLObserved      bool
	DescriptorChainObserved           bool
	FreshEmptyObserved                bool
	ExclusiveRootReopenDeniedObserved bool // observed only during read-only probe; not a held lease
	ExclusiveLeaseHeld                bool // always false here
	BootstrapAuthorized               bool // always false
	Reason                            string
}

func windowsBoundaryUnavailable() WindowsFreshBoundary {
	return WindowsFreshBoundary{Reason: "windows-native-ownership-or-lease-unverified"}
}

// Deliberately narrow DOS spelling. No UNC, device/extended paths,
// alternative streams, path traversal, case-folded Tori name, trailing
// spaces/dots or reserved device names. Handle identity + final path
// checks are still required; this parser is not a path ownership proof.
func windowsFreshComponents(path string) (string, []string, bool) {
	if !utf8.ValidString(path) || len(path) < 8 || len(path) > 8192 ||
		path[0] < 'A' || path[0] > 'Z' || path[1] != ':' || path[2] != '\\' || strings.Contains(path, "/") {
		return "", nil, false
	}
	parts := strings.Split(path[3:], "\\")
	if len(parts) < 2 || parts[len(parts)-1] != "Tori" {
		return "", nil, false
	}
	for _, p := range parts {
		if p == "" || p == "." || p == ".." || strings.HasSuffix(p, ".") || strings.HasSuffix(p, " ") || len(p) > 1020 {
			return "", nil, false
		}
		for _, r := range p {
			if r < 32 || r == 127 || strings.ContainsRune(`<>:"|?*`, r) {
				return "", nil, false
			}
		}
		stem := strings.ToUpper(strings.SplitN(p, ".", 2)[0])
		switch stem {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
			return "", nil, false
		}
		if strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT") {
			suffix := stem[3:]
			if (len(suffix) == 1 && suffix[0] >= '1' && suffix[0] <= '9') || suffix == "¹" || suffix == "²" || suffix == "³" {
				return "", nil, false
			}
		}
	}
	return path[:3], parts, true
}

// Normalized ACL evidence extracted only from handle-bound OS metadata in
// the native adapter. Unknown/complex ACE, missing/null/defaulted/unprotected
// ACL, other SID or incomplete owner inheritance denies. No DACL change.
type windowsACEReview struct {
	principal string
	flags     uint8
	mask      uint32
}

const windowsFullFileAccess uint32 = 0x001f01ff

func strictWindowsRootACL(ownerMatches, defaulted, present, protected bool, aces []windowsACEReview) bool {
	if !ownerMatches || defaulted || !present || !protected || len(aces) == 0 || len(aces) > 16 {
		return false
	}
	ownerFull := false
	for _, a := range aces {
		if a.principal != "owner" && a.principal != "system" && a.principal != "administrators" {
			return false
		}
		if a.flags&^uint8(3) != 0 || a.mask == 0 || a.mask&^windowsFullFileAccess != 0 {
			return false
		}
		if a.principal == "owner" && a.flags == 3 && a.mask == windowsFullFileAccess {
			ownerFull = true
		}
	}
	return ownerFull
}
