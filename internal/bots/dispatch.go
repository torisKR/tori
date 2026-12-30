package bots

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxMentionTextBytes  = 16384
	MaxMentionProfiles   = 128
	MaxMentionLabelBytes = 128
	MaxMentionFanout     = 6
)

// PlanMentionDispatch validates bounded, explicit mention routing, then selects
// enabled bot profiles via Alma's original parser. This only returns a plan:
// callers must establish authorization and apply separate execution admission.
// Bare-name routing is intentionally disabled at this entry point.
func PlanMentionDispatch(text string, candidates []BotProfile, excludeBotID string, maxFanout int) ([]BotProfile, error) {
	if maxFanout < 1 || maxFanout > MaxMentionFanout {
		return nil, fmt.Errorf("max fanout must be between 1 and %d", MaxMentionFanout)
	}
	if len(text) > MaxMentionTextBytes || !utf8.ValidString(text) {
		return nil, fmt.Errorf("message must be valid UTF-8 and at most %d bytes", MaxMentionTextBytes)
	}
	if len(candidates) > MaxMentionProfiles {
		return nil, fmt.Errorf("at most %d bot profiles are allowed", MaxMentionProfiles)
	}
	if excludeBotID != "" && !validMentionLabel(excludeBotID) {
		return nil, fmt.Errorf("invalid excluded bot ID")
	}
	ids := make(map[string]struct{}, len(candidates))
	for i, bot := range candidates {
		if !validMentionLabel(bot.ID) || !validMentionLabel(bot.Slug) || !validMentionLabel(bot.Name) {
			return nil, fmt.Errorf("invalid bot profile at position %d", i)
		}
		if _, duplicate := ids[bot.ID]; duplicate {
			return nil, fmt.Errorf("duplicate bot ID at position %d", i)
		}
		ids[bot.ID] = struct{}{}
	}
	return ExtractMentionedBots(text, candidates, excludeBotID, maxFanout, false), nil
}

func validMentionLabel(value string) bool {
	if len(value) > MaxMentionLabelBytes || !utf8.ValidString(value) || strings.TrimSpace(value) == "" {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
