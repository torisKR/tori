package schema

import "github.com/yetone/alma/server-go/internal/torischema"

// Delegate the exact historical base statements to the corpus-free literal
// package. createTables still runs its two groups at the same old locations.
func freshBaseSchemaDDL() (initial, indexes []string) { return torischema.BaseDDL() }
