package bots

// BotProfile is Tori's reduced, non-persistent view of Alma's bot profile.
// It intentionally carries only fields needed by the mention router.
type BotProfile struct {
	ID      string `json:"id"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}
