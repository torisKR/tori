package sidecar

import (
	"reflect"
	"testing"
)

func TestDefaultBotProfilePreservesExplicitEnv(t *testing.T) {
	tests := []struct {
		name      string
		windows   bool
		env, want []string
	}{
		{"absent", false, []string{"A=1"}, []string{"A=1", "TORI_BOT_PROFILE=eco"}},
		{"balanced", false, []string{"TORI_BOT_PROFILE=balanced"}, []string{"TORI_BOT_PROFILE=balanced"}},
		{"blank", false, []string{"TORI_BOT_PROFILE="}, []string{"TORI_BOT_PROFILE="}},
		{"override", false, []string{"TORI_BOT_PROFILE=balanced", "TORI_BOT_PROFILE=focus"}, []string{"TORI_BOT_PROFILE=balanced", "TORI_BOT_PROFILE=focus"}},
		{"windows case", true, []string{"TORI_BOT_PROFILE=balanced", "tori_bot_profile=focus"}, []string{"TORI_BOT_PROFILE=balanced", "tori_bot_profile=focus"}},
		{"unix case", false, []string{"tori_bot_profile=focus"}, []string{"tori_bot_profile=focus", "TORI_BOT_PROFILE=eco"}},
		{"prefix", false, []string{"TORI_BOT_PROFILE_CUSTOM=focus"}, []string{"TORI_BOT_PROFILE_CUSTOM=focus", "TORI_BOT_PROFILE=eco"}},
	}
	for _, x := range tests {
		t.Run(x.name, func(t *testing.T) {
			before := append([]string(nil), x.env...)
			if got := defaultToriBotProfile(x.env, x.windows); !reflect.DeepEqual(got, x.want) {
				t.Fatalf("env = %q, want %q", got, x.want)
			}
			if !reflect.DeepEqual(x.env, before) {
				t.Fatalf("input modified: %q", x.env)
			}
		})
	}
}
