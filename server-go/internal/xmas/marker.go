// Package xmas preserves a narrow legacy text-marker compatibility API.
// Tori does not ship or trigger the upstream seasonal media feature.
package xmas

import "strings"

// Marker is the reserved legacy marker formerly injected by the allowed
// upstream turnprompt source. It is plain text and has no media behavior.
const Marker = "<span christmas>"

// Strip removes the reserved legacy marker while leaving other response text
// unchanged. It never invokes a player, downloads media, or generates music.
func Strip(s string) string { return strings.ReplaceAll(s, Marker, "") }
