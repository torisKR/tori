package main

import "testing"

func TestToriPreviewAskpassMarkers(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"ordinary launch", nil, false},
		{"generic SSH configuration only", map[string]string{"SSH_ASKPASS": "/test/helper", "SSH_ASKPASS_REQUIRE": "force"}, false},
		{"unrelated marker prefix", map[string]string{"ALMA_SSH_ASKPASS_TOKEN_TEST": "dummy"}, false},
		{"legacy address alone", map[string]string{"ALMA_SSH_ASKPASS_AT": "synthetic"}, true},
		{"legacy token alone", map[string]string{"ALMA_SSH_ASKPASS_TOKEN": "synthetic"}, true},
		{"both legacy markers", map[string]string{"ALMA_SSH_ASKPASS_AT": "synthetic", "ALMA_SSH_ASKPASS_TOKEN": "synthetic"}, true},
		{"empty address marker", map[string]string{"ALMA_SSH_ASKPASS_AT": ""}, true},
		{"empty token marker", map[string]string{"ALMA_SSH_ASKPASS_TOKEN": ""}, true},
		{"empty prompt marker", map[string]string{"SSH_ASKPASS_PROMPT": ""}, true},
		{"notice prompt", map[string]string{"SSH_ASKPASS_PROMPT": "none"}, true},
		{"confirm prompt", map[string]string{"SSH_ASKPASS_PROMPT": "confirm"}, true},
		{"caller cannot opt out of preview", map[string]string{"TORI_SOURCE_PREVIEW": "0", "ALMA_SSH_ASKPASS_AT": "synthetic"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookup := func(key string) (string, bool) {
				switch key {
				case "ALMA_SSH_ASKPASS_AT", "ALMA_SSH_ASKPASS_TOKEN", "SSH_ASKPASS_PROMPT":
				default:
					t.Fatalf("unexpected lookup outside invocation markers: %s", key)
				}
				v, present := tc.env[key]
				return v, present
			}
			if got := toriPreviewAskpassRequested(lookup); got != tc.want {
				t.Fatalf("askpass requested = %t, want %t", got, tc.want)
			}
		})
	}
}
