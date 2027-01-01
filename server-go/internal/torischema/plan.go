// Package torischema holds the single-source, literal-only ordinary fresh
// schema. Unlike internal/schema it has no legacy migrator or corpus imports.
// Nothing here creates, opens, mutates, reads or authorizes a database.
package torischema

// FreshOrdinary80DDL is the exact separately source-reviewed execution order
// of the existing 76-table and memory four-table ordinary fixture. Calling
// code must execute the entire slice only inside a newly owned transaction.
// Includes 80 ordinary tables, 132 reviewed named indexes and reference
// triggers; no vector virtual table, legacy data repairs, FTS or markers.
func FreshOrdinary80DDL() []string {
	base, baseIndexes := BaseDDL()
	ordinary := OrdinaryDDL()
	memory := MemoryDDL()
	var all []string
	for _, group := range [][]string{base, ordinary.LaterTables, ordinary.ReferenceDDL, ordinary.AddColumns, baseIndexes, ordinary.ExtraIndexes, memory.Tables, memory.AddColumns, memory.Indexes} {
		all = append(all, group...)
	}
	return all
}
