package schema

import (
	"errors"
	"github.com/yetone/alma/server-go/internal/torischema"
)

type freshMemoryOrdinaryPlan struct{ tables, addColumns, indexes []string }

func freshMemorySchemaDDL() freshMemoryOrdinaryPlan {
	p := torischema.MemoryDDL()
	return freshMemoryOrdinaryPlan{p.Tables, p.AddColumns, p.Indexes}
}

// Source correspondence evidence only, never an executable DDL statement in
// the ordinary plan. The exact native/WASM vec0 runtime, its dimension and
// shadow layout, and both languages' read/write readiness must be verified
// separately before a complete owned-fresh bootstrap may use this schema.
const freshMemoryRequiredVectorDDL = `CREATE VIRTUAL TABLE IF NOT EXISTS memory_embeddings USING vec0(
                memory_id TEXT PRIMARY KEY,
                embedding FLOAT[1536]
            )`

var errFreshMemoryVectorUnavailable = errors.New("Tori memory bootstrap unavailable: reviewed memory_embeddings vec0 runtime and complete owned schema required; ordinary memory schema is not service readiness")

// This review-only gate cannot authorize memory startup, even after all four
// ordinary memory tables are present. A future integrated launcher must
// establish real ownership and vector/runtime completeness on both sides;
// absence of an embedding provider is not a substitute for vec0 readiness.
func freshMemoryBootstrapGate() error { return errFreshMemoryVectorUnavailable }
