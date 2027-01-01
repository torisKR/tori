package torischema

// MemoryPlan is a prospective ordinary schema fragment only.
// It complements the separately reviewed ordinary 76-table plan. No runtime
// startup, migration, handler, provider or existing DB invokes this function.
// The four CREATE TABLE statements, user_id ADD and nine named Indexes mirror
// the shared Go/Node source; the two sleep-token ADDs are already present in
// the fresh CREATE declaration. The final ordinary user/update index is
// declared by both deferred startup index inventories, but a fresh empty
// profile may create it without calling their old background methods.
//
// Crucially, memory_embeddings is a required vec0 virtual table, even when an
// embedding provider is absent (memory writes, deletion, archive/sleep and
// search still depend on its exact schema). It is NOT in these executable
// ordinary slices. This must not be used as a plain-table fallback, a partial
// runtime memory database or a reason to skip the required vector proof.
type MemoryPlan struct {
	Tables, AddColumns, Indexes []string
}

func MemoryDDL() MemoryPlan {
	return MemoryPlan{
		Tables: []string{
			`CREATE TABLE IF NOT EXISTS memories (
                id TEXT PRIMARY KEY,
                content TEXT NOT NULL,
                metadata TEXT NOT NULL,
                thread_id TEXT REFERENCES chat_threads(id) ON DELETE SET NULL,
                message_id TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS memory_metadata (
                key TEXT PRIMARY KEY,
                value TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS memory_archive (
                id TEXT PRIMARY KEY,
                original_id TEXT NOT NULL,
                content TEXT NOT NULL,
                metadata TEXT NOT NULL,
                thread_id TEXT,
                message_id TEXT,
                user_id TEXT,
                original_created_at TEXT NOT NULL,
                original_updated_at TEXT NOT NULL,
                archived_at TEXT NOT NULL,
                archived_reason TEXT NOT NULL,
                archived_by TEXT NOT NULL,
                merged_into TEXT
            )`,
			`CREATE TABLE IF NOT EXISTS memory_sleep_runs (
                id TEXT PRIMARY KEY,
                started_at TEXT NOT NULL,
                ended_at TEXT,
                status TEXT NOT NULL,
                trigger TEXT NOT NULL,
                examined INTEGER NOT NULL DEFAULT 0,
                archived_exact INTEGER NOT NULL DEFAULT 0,
                archived_expired INTEGER NOT NULL DEFAULT 0,
                archived_orphan INTEGER NOT NULL DEFAULT 0,
                archived_similarity INTEGER NOT NULL DEFAULT 0,
                archived_llm INTEGER NOT NULL DEFAULT 0,
                input_tokens INTEGER NOT NULL DEFAULT 0,
                output_tokens INTEGER NOT NULL DEFAULT 0,
                error TEXT
            )`,
		},
		AddColumns: []string{
			`ALTER TABLE memories ADD COLUMN user_id TEXT`,
		},
		Indexes: []string{
			`CREATE INDEX IF NOT EXISTS idx_memories_thread_id ON memories(thread_id)`,
			`CREATE INDEX IF NOT EXISTS idx_memories_created_at ON memories(created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_memories_updated_at ON memories(updated_at)`,
			`CREATE INDEX IF NOT EXISTS idx_memory_archive_archived_at ON memory_archive(archived_at DESC)`,
			`CREATE INDEX IF NOT EXISTS idx_memory_archive_archived_by ON memory_archive(archived_by)`,
			`CREATE INDEX IF NOT EXISTS idx_memory_archive_user_id ON memory_archive(user_id)`,
			`CREATE INDEX IF NOT EXISTS idx_memory_sleep_runs_started_at ON memory_sleep_runs(started_at DESC)`,
			`CREATE INDEX IF NOT EXISTS idx_memories_user_id ON memories(user_id)`,
			`CREATE INDEX IF NOT EXISTS idx_memories_user_updated ON memories(user_id, updated_at)`,
		},
	}
}
