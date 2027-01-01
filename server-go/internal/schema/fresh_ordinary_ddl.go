package schema

import "github.com/yetone/alma/server-go/internal/torischema"

type ordinaryFreshDDL struct{ laterTables, addColumns, extraIndexes, referenceDDL []string }

// Preserve existing source-review callsites without importing the legacy
// schema package from the independent fresh-only bootstrap.
func freshOrdinarySchemaDDL() ordinaryFreshDDL {
	p := torischema.OrdinaryDDL()
	return ordinaryFreshDDL{p.LaterTables, p.AddColumns, p.ExtraIndexes, p.ReferenceDDL}
}
