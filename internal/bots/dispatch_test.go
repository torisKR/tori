package bots

import (
	"slices"
	"strings"
	"testing"
)

func TestPlanMentionDispatchBoundedExplicit(t *testing.T) {
	team := []BotProfile{
		{ID: "lead", Slug: "lead", Name: "기획팀장", Enabled: true},
		{ID: "qa", Slug: "qa", Name: "검수봇", Enabled: true},
		{ID: "design", Slug: "design", Name: "디자인", Enabled: true},
		{ID: "off", Slug: "off", Name: "중지봇", Enabled: false},
	}
	cases := []struct {
		name, input, exclude string
		cap                  int
		want                 []string
	}{
		{"Korean particles", "@검수봇은 테스트해 @디자인은 검토", "", 2, []string{"qa", "design"}},
		{"explicit only", "디자인 검수봇", "", 2, nil},
		{"all cap", "@all", "", 2, []string{"lead", "qa"}},
		{"all except speaker", "@all", "lead", 6, []string{"qa", "design"}},
		{"disabled", "@off", "", 2, nil},
		{"duplicate mention", "@qa @qa @design", "", 2, []string{"qa", "design"}},
		{"order", "@design @qa", "", 1, []string{"design"}},
		{"email", "mail me@qa.dev", "", 2, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := PlanMentionDispatch(c.input, team, c.exclude, c.cap)
			if err != nil || !slices.Equal(botIDs(got), c.want) {
				t.Fatalf("got %v err=%v; want %v", botIDs(got), err, c.want)
			}
		})
	}
}

func TestPlanMentionDispatchRejectsUnboundedInput(t *testing.T) {
	valid := []BotProfile{{ID: "qa", Slug: "qa", Name: "QA", Enabled: true}}
	duplicateIDs := append(slices.Clone(valid), BotProfile{ID: "qa", Slug: "second", Name: "Second", Enabled: true})
	cases := []struct {
		name, input, exclude string
		profiles             []BotProfile
		max                  int
	}{
		{"fanout zero", "@all", "", valid, 0},
		{"fanout seven", "@all", "", valid, 7},
		{"negative fanout", "@all", "", valid, -2},
		{"oversize text", strings.Repeat("a", 16385), "", valid, 1},
		{"invalid UTF8", "@qa\xff", "", valid, 1},
		{"too many bots", "@all", "", make([]BotProfile, 129), 1},
		{"duplicate ID", "@all", "", duplicateIDs, 2},
		{"empty ID", "@all", "", []BotProfile{{Slug: "qa", Name: "QA", Enabled: true}}, 1},
		{"oversize label", "@all", "", []BotProfile{{ID: "qa", Slug: strings.Repeat("x", 129), Name: "QA", Enabled: true}}, 1},
		{"invalid label", "@all", "", []BotProfile{{ID: "qa", Slug: "q\x00a", Name: "QA", Enabled: true}}, 1},
		{"oversize exclude", "@all", strings.Repeat("x", 129), valid, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := PlanMentionDispatch(c.input, c.profiles, c.exclude, c.max)
			if err == nil || len(got) != 0 {
				t.Fatalf("expected rejection without results, got %v err=%v", got, err)
			}
		})
	}
}
