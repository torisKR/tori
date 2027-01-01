package torifts

import "testing"

func TestStrictWindowsFreshPathPolicy(t *testing.T) {
	for _, s := range []string{`C:\Users\Toris\AppData\Roaming\Tori`, `D:\사용자\Tori`} {
		v, p, ok := windowsFreshComponents(s)
		if !ok || len(v) != 3 || p[len(p)-1] != "Tori" {
			t.Fatal("canonical fixture denied")
		}
	}
	for _, s := range []string{`\\server\share\Tori`, `\\?\C:\Users\Tori`, `C:Tori`, `C:\Tori`, `c:\Users\Tori`, `C:\Users\tori`, `C:\Users\..\Tori`, `C:\Users\\Tori`, `C:\Users.\Tori`, `C:\Users \Tori`, `C:\Users\foo:bar\Tori`, `C:\Users\CON.txt\Tori`, `C:\Users\COM¹\Tori`, `C:/Users/Tori`} {
		if _, _, ok := windowsFreshComponents(s); ok {
			t.Fatalf("unsafe root spelling accepted %q", s)
		}
	}
}
func TestStrictWindowsRootACLPolicy(t *testing.T) {
	allowed := []windowsACEReview{{"owner", 3, windowsFullFileAccess}, {"system", 3, windowsFullFileAccess}, {"administrators", 3, windowsFullFileAccess}}
	if !strictWindowsRootACL(true, false, true, true, allowed) {
		t.Fatal("strict ownership fixture denied")
	}
	for _, tc := range []struct {
		name                           string
		owner, def, present, protected bool
		aces                           []windowsACEReview
	}{
		{"foreign-owner", false, false, true, true, allowed}, {"defaulted", true, true, true, true, allowed}, {"missing", true, false, false, true, allowed},
		{"unprotected", true, false, true, false, allowed}, {"null/empty", true, false, true, true, nil},
		{"foreign-read", true, false, true, true, append(append([]windowsACEReview(nil), allowed...), windowsACEReview{"others", 0, 1})},
		{"inherit-only", true, false, true, true, []windowsACEReview{{"owner", 11, windowsFullFileAccess}}},
		{"inherited", true, false, true, true, []windowsACEReview{{"owner", 19, windowsFullFileAccess}}},
		{"missing-inheritance", true, false, true, true, []windowsACEReview{{"owner", 0, windowsFullFileAccess}}},
		{"incomplete-owner", true, false, true, true, []windowsACEReview{{"owner", 3, 1}}},
		{"generic-unreviewed-mask", true, false, true, true, []windowsACEReview{{"owner", 3, 0x10000000}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strictWindowsRootACL(tc.owner, tc.def, tc.present, tc.protected, tc.aces) {
				t.Fatal("ambiguous ACL accepted")
			}
		})
	}
}
