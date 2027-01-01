package schema

// freshBaseSchemaDDL returns the fixed initial ordinary table statements and
// the existing base indexes in their historical order. It is intentionally
// side-effect free: no SQLite open, migrations, seed data, FTS/vec0 tables,
// deferred conversions, or independent-profile markers are performed here.
//
// This is a partial fresh bootstrap building block, not a complete app
// database. createTables still executes the first group at its former
// location and the second after its existing migrations, unchanged. A future
// separately reviewed fresh-only initializer can apply both to a newly owned
// empty database in one transaction without those inherited migrations.
func freshBaseSchemaDDL() (initial, indexes []string) {
	createThreadsTable := `
            CREATE TABLE IF NOT EXISTS chat_threads (
                id TEXT PRIMARY KEY,
                title TEXT NOT NULL,
                model TEXT,
                is_generating BOOLEAN DEFAULT FALSE,
                reasoning_effort TEXT DEFAULT 'medium',
                metadata TEXT DEFAULT '{}',
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createMessagesTable := `
            CREATE TABLE IF NOT EXISTS chat_messages (
                id TEXT PRIMARY KEY,
                thread_id TEXT NOT NULL,
                parent_id TEXT,
                slot_id TEXT,
                depth INTEGER NOT NULL DEFAULT 0,
                message TEXT NOT NULL,
                timestamp TEXT NOT NULL,
                metadata TEXT DEFAULT '{}',
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL,
                FOREIGN KEY (thread_id) REFERENCES chat_threads(id) ON DELETE CASCADE
            )
        `
	createSettingsTable := `
            CREATE TABLE IF NOT EXISTS app_settings (
                id TEXT PRIMARY KEY DEFAULT 'default',
                settings_data TEXT NOT NULL,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createAgentMissionsTable := `
            CREATE TABLE IF NOT EXISTS agent_missions (
                id TEXT PRIMARY KEY,
                thread_id TEXT NOT NULL REFERENCES chat_threads(id) ON DELETE CASCADE,
                root_message_id TEXT NOT NULL,
                title TEXT NOT NULL,
                objective TEXT NOT NULL,
                status TEXT NOT NULL DEFAULT 'running',
                shared_summary TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createAgentRunsTable := `
            CREATE TABLE IF NOT EXISTS agent_runs (
                id TEXT PRIMARY KEY,
                mission_id TEXT NOT NULL REFERENCES agent_missions(id) ON DELETE CASCADE,
                task_id TEXT NOT NULL UNIQUE,
                agent_id TEXT NOT NULL,
                agent_name TEXT NOT NULL,
                parent_run_id TEXT,
                spawned_by_handoff_id TEXT,
                execution_mode TEXT NOT NULL,
                model TEXT,
                status TEXT NOT NULL DEFAULT 'queued',
                input_summary TEXT NOT NULL,
                output_summary TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createAgentHandoffsTable := `
            CREATE TABLE IF NOT EXISTS agent_handoffs (
                id TEXT PRIMARY KEY,
                mission_id TEXT NOT NULL REFERENCES agent_missions(id) ON DELETE CASCADE,
                from_run_id TEXT,
                to_agent_id TEXT NOT NULL,
                to_agent_name TEXT NOT NULL,
                to_run_id TEXT,
                status TEXT NOT NULL DEFAULT 'created',
                packet TEXT NOT NULL,
                result_summary TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createMissionSprintsTable := `
            CREATE TABLE IF NOT EXISTS mission_sprints (
                id TEXT PRIMARY KEY,
                mission_id TEXT NOT NULL REFERENCES agent_missions(id) ON DELETE CASCADE,
                sprint_number INTEGER NOT NULL,
                title TEXT NOT NULL,
                description TEXT NOT NULL,
                agent_id TEXT,
                status TEXT NOT NULL DEFAULT 'pending',
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createSprintContractsTable := `
            CREATE TABLE IF NOT EXISTS sprint_contracts (
                id TEXT PRIMARY KEY,
                sprint_id TEXT NOT NULL REFERENCES mission_sprints(id) ON DELETE CASCADE,
                version INTEGER NOT NULL DEFAULT 1,
                criteria TEXT NOT NULL,
                negotiation_log TEXT,
                status TEXT NOT NULL DEFAULT 'draft',
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createSprintEvaluationsTable := `
            CREATE TABLE IF NOT EXISTS sprint_evaluations (
                id TEXT PRIMARY KEY,
                sprint_id TEXT NOT NULL REFERENCES mission_sprints(id) ON DELETE CASCADE,
                contract_id TEXT NOT NULL REFERENCES sprint_contracts(id) ON DELETE CASCADE,
                attempt_number INTEGER NOT NULL DEFAULT 1,
                generator_run_id TEXT,
                evaluator_run_id TEXT,
                grades TEXT NOT NULL,
                overall_passed INTEGER NOT NULL DEFAULT 0,
                feedback_summary TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createProvidersTable := `
            CREATE TABLE IF NOT EXISTS providers (
                id TEXT PRIMARY KEY,
                name TEXT NOT NULL,
                type TEXT NOT NULL,
                api_key TEXT NOT NULL,
                models TEXT NOT NULL,
                base_url TEXT,
                api_version TEXT,
                enabled BOOLEAN NOT NULL DEFAULT 1,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createModelCapabilitiesCacheTable := `
            CREATE TABLE IF NOT EXISTS model_capabilities_cache (
                id TEXT PRIMARY KEY,
                capabilities TEXT NOT NULL,
                fetched_at TEXT NOT NULL,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createProviderModelsCacheTable := `
            CREATE TABLE IF NOT EXISTS provider_models_cache (
                id TEXT PRIMARY KEY,
                provider_id TEXT NOT NULL,
                models TEXT NOT NULL,
                fetched_at TEXT NOT NULL,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createThreadDiffStatsCacheTable := `
            CREATE TABLE IF NOT EXISTS thread_diff_stats_cache (
                id TEXT PRIMARY KEY,
                thread_updated_at TEXT NOT NULL,
                additions INTEGER NOT NULL DEFAULT 0,
                deletions INTEGER NOT NULL DEFAULT 0,
                files_changed INTEGER NOT NULL DEFAULT 0,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createToolGroupSummariesTable := `
            CREATE TABLE IF NOT EXISTS tool_group_summaries (
                segment_key TEXT PRIMARY KEY,
                thread_id TEXT NOT NULL,
                message_id TEXT NOT NULL,
                tool_signature TEXT,
                summaries TEXT NOT NULL,
                model TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createPromptAppsTable := `
            CREATE TABLE IF NOT EXISTS prompt_apps (
                id TEXT PRIMARY KEY,
                name TEXT NOT NULL,
                description TEXT,
                icon TEXT,
                prompt_template TEXT NOT NULL,
                placeholders TEXT NOT NULL DEFAULT '[]',
                model TEXT,
                enabled INTEGER NOT NULL DEFAULT 1,
                shortcut TEXT,
                sort_order INTEGER NOT NULL DEFAULT 0,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createPromptAppExecutionsTable := `
            CREATE TABLE IF NOT EXISTS prompt_app_executions (
                id TEXT PRIMARY KEY,
                prompt_app_id TEXT NOT NULL,
                thread_id TEXT,
                input_values TEXT NOT NULL,
                generated_prompt TEXT NOT NULL,
                attachment_count INTEGER NOT NULL DEFAULT 0,
                created_at TEXT NOT NULL,
                FOREIGN KEY (prompt_app_id) REFERENCES prompt_apps(id) ON DELETE CASCADE,
                FOREIGN KEY (thread_id) REFERENCES chat_threads(id) ON DELETE SET NULL
            )
        `
	// Derived cache table for gallery images (assistant image parts).
	// Safe to rebuild at any time; no user-authored data is stored here.
	createGalleryImagesTable := `
            CREATE TABLE IF NOT EXISTS gallery_images (
                id TEXT PRIMARY KEY,
                message_id TEXT NOT NULL,
                thread_id TEXT NOT NULL,
                thread_title TEXT NOT NULL,
                part_index INTEGER NOT NULL,
                media_type TEXT NOT NULL,
                filename TEXT,
                width INTEGER,
                height INTEGER,
                aspect_ratio REAL,
                file_path TEXT,
                created_at TEXT NOT NULL,
                FOREIGN KEY (message_id) REFERENCES chat_messages(id) ON DELETE CASCADE
            )
        `
	// MCP servers table for storing installed MCP server configurations
	createMCPServersTable := `
            CREATE TABLE IF NOT EXISTS mcp_servers (
                id TEXT PRIMARY KEY,
                registry_id TEXT,
                name TEXT NOT NULL,
                description TEXT,
                config TEXT NOT NULL,
                enabled INTEGER NOT NULL DEFAULT 1,
                status TEXT NOT NULL DEFAULT 'disconnected',
                last_error TEXT,
                installed_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	// Workspaces table for tool execution context directories
	createWorkspacesTable := `
            CREATE TABLE IF NOT EXISTS workspaces (
                id TEXT PRIMARY KEY,
                path TEXT NOT NULL,
                name TEXT NOT NULL,
                is_temporary INTEGER NOT NULL DEFAULT 0,
                show_in_list INTEGER NOT NULL DEFAULT 1,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	// Remote hosts table for SSH-backed remote workspaces
	createRemoteHostsTable := `
            CREATE TABLE IF NOT EXISTS remote_hosts (
                id TEXT PRIMARY KEY,
                name TEXT NOT NULL,
                ssh_target TEXT NOT NULL,
                port INTEGER,
                identity_file TEXT,
                source TEXT NOT NULL DEFAULT 'manual',
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	// Email accounts (mailboxes connected as a Channel)
	createEmailAccountsTable := `
            CREATE TABLE IF NOT EXISTS email_accounts (
                id TEXT PRIMARY KEY,
                name TEXT NOT NULL,
                email TEXT NOT NULL,
                imap_host TEXT NOT NULL,
                imap_port INTEGER NOT NULL DEFAULT 993,
                imap_secure INTEGER NOT NULL DEFAULT 1,
                smtp_host TEXT NOT NULL,
                smtp_port INTEGER NOT NULL DEFAULT 465,
                smtp_secure INTEGER NOT NULL DEFAULT 1,
                username TEXT NOT NULL,
                password TEXT NOT NULL,
                enabled INTEGER NOT NULL DEFAULT 1,
                notify INTEGER NOT NULL DEFAULT 1,
                last_uid INTEGER NOT NULL DEFAULT 0,
                uid_validity TEXT,
                last_checked_at TEXT,
                status TEXT NOT NULL DEFAULT 'unknown',
                status_error TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	// Inbox items (原料仓) — ingested emails, processed via @-references
	createInboxItemsTable := `
            CREATE TABLE IF NOT EXISTS inbox_items (
                id TEXT PRIMARY KEY,
                account_id TEXT NOT NULL,
                uid INTEGER,
                message_id TEXT,
                subject TEXT,
                from_addr TEXT,
                to_addrs TEXT,
                cc_addrs TEXT,
                date TEXT,
                snippet TEXT,
                body_text TEXT,
                body_html TEXT,
                attachments TEXT,
                status TEXT NOT NULL DEFAULT 'pending',
                draft TEXT,
                sent_at TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	// Quick Prompts table for simple reusable prompts
	createPromptsTable := `
            CREATE TABLE IF NOT EXISTS prompts (
                id TEXT PRIMARY KEY,
                name TEXT NOT NULL UNIQUE,
                content TEXT NOT NULL,
                sort_order INTEGER NOT NULL DEFAULT 0,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	// Skills table for storing Claude Skills preferences
	createSkillsTable := `
            CREATE TABLE IF NOT EXISTS skills (
                id TEXT PRIMARY KEY,
                path TEXT NOT NULL,
                enabled INTEGER NOT NULL DEFAULT 1,
                sort_order INTEGER NOT NULL DEFAULT 0,
                updated_at TEXT NOT NULL
            )
        `
	// Plugins table for storing plugin installation states
	createPluginsTable := `
            CREATE TABLE IF NOT EXISTS plugins (
                id TEXT PRIMARY KEY,
                name TEXT NOT NULL,
                version TEXT NOT NULL,
                description TEXT NOT NULL,
                author TEXT NOT NULL,
                icon TEXT,
                source TEXT NOT NULL,
                source_path TEXT NOT NULL,
                install_url TEXT,
                manifest TEXT NOT NULL,
                enabled INTEGER NOT NULL DEFAULT 1,
                settings TEXT NOT NULL DEFAULT '{}',
                installed_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	// Plugin permissions table
	createPluginPermissionsTable := `
            CREATE TABLE IF NOT EXISTS plugin_permissions (
                id TEXT PRIMARY KEY,
                plugin_id TEXT NOT NULL REFERENCES plugins(id) ON DELETE CASCADE,
                permission TEXT NOT NULL,
                status TEXT NOT NULL DEFAULT 'pending',
                granted_at TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL,
                UNIQUE(plugin_id, permission)
            )
        `
	// MCP OAuth tokens table for storing OAuth credentials per MCP server
	// Note: No foreign key constraint because servers can come from config file (not just database)
	createMCPOAuthTokensTable := `
            CREATE TABLE IF NOT EXISTS mcp_oauth_tokens (
                id TEXT PRIMARY KEY,
                server_id TEXT NOT NULL,
                authorization_server_url TEXT,
                resource_url TEXT,
                client_id TEXT,
                client_secret TEXT,
                client_id_issued_at INTEGER,
                client_secret_expires_at INTEGER,
                access_token TEXT,
                refresh_token TEXT,
                token_type TEXT,
                expires_at INTEGER,
                scope TEXT,
                code_verifier TEXT,
                last_refresh_at TEXT,
                last_error_at TEXT,
                last_error TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	// Custom themes table for user-created base46 color themes
	createCustomThemesTable := `
            CREATE TABLE IF NOT EXISTS custom_themes (
                id TEXT PRIMARY KEY,
                name TEXT NOT NULL UNIQUE,
                display_name TEXT NOT NULL,
                type TEXT NOT NULL CHECK(type IN ('dark', 'light')),
                base_30 TEXT NOT NULL,
                base_16 TEXT NOT NULL,
                based_on TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	// Thread labels table for GTD sidebar mode
	createThreadLabelsTable := `
            CREATE TABLE IF NOT EXISTS thread_labels (
                id TEXT PRIMARY KEY,
                name TEXT NOT NULL,
                color TEXT NOT NULL,
                sort_order INTEGER NOT NULL DEFAULT 0,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	// Channel mappings table for Telegram/Discord integration
	createChannelMappingsTable := `
            CREATE TABLE IF NOT EXISTS channel_mappings (
                id TEXT PRIMARY KEY,
                platform TEXT NOT NULL,
                external_chat_id TEXT NOT NULL,
                external_user_id TEXT NOT NULL,
                thread_id TEXT NOT NULL REFERENCES chat_threads(id) ON DELETE CASCADE,
                is_active INTEGER DEFAULT 1,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	// Migrations tracking table
	createMigrationsTable := `
            CREATE TABLE IF NOT EXISTS migrations (
                name TEXT PRIMARY KEY,
                executed_at TEXT NOT NULL
            )
        `
	// Agent Operation Tracing: one Execution Snapshot per generation turn.
	// The op row is created the instant a generation starts (status 'running',
	// reason 'unrecorded'); per-step truth is written from onStepFinish. This is
	// a non-droppable side-effect of streaming, so a turn can never end with a
	// silently empty record (the bug this infra was built to kill).
	createAgentOpTracesTable := `
            CREATE TABLE IF NOT EXISTS agent_op_traces (
                id TEXT PRIMARY KEY,
                message_id TEXT NOT NULL,
                thread_id TEXT NOT NULL,
                surface TEXT NOT NULL DEFAULT 'chat',
                model TEXT,
                provider_id TEXT,
                status TEXT NOT NULL DEFAULT 'running',
                turn_end_reason TEXT NOT NULL DEFAULT 'unrecorded',
                turn_end_reason_normalized TEXT,
                turn_end_reason_source TEXT NOT NULL DEFAULT 'pending',
                step_count INTEGER NOT NULL DEFAULT 0,
                input_tokens INTEGER NOT NULL DEFAULT 0,
                output_tokens INTEGER NOT NULL DEFAULT 0,
                cached_input_tokens INTEGER NOT NULL DEFAULT 0,
                cache_write_input_tokens INTEGER NOT NULL DEFAULT 0,
                reasoning_tokens INTEGER NOT NULL DEFAULT 0,
                total_tokens INTEGER NOT NULL DEFAULT 0,
                context_tokens INTEGER NOT NULL DEFAULT 0,
                duration_ms INTEGER NOT NULL DEFAULT 0,
                error_name TEXT,
                error_message TEXT,
                provider_response_id TEXT,
                metadata TEXT,
                started_at TEXT NOT NULL,
                ended_at TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `
	createAgentOpTraceStepsTable := `
            CREATE TABLE IF NOT EXISTS agent_op_trace_steps (
                id TEXT PRIMARY KEY,
                op_id TEXT NOT NULL,
                message_id TEXT NOT NULL,
                thread_id TEXT NOT NULL,
                seq INTEGER NOT NULL,
                step_number INTEGER NOT NULL,
                step_type TEXT NOT NULL,
                raw_finish_reason TEXT,
                finish_reason TEXT,
                input_tokens INTEGER NOT NULL DEFAULT 0,
                output_tokens INTEGER NOT NULL DEFAULT 0,
                cached_input_tokens INTEGER NOT NULL DEFAULT 0,
                cache_write_input_tokens INTEGER NOT NULL DEFAULT 0,
                reasoning_tokens INTEGER NOT NULL DEFAULT 0,
                total_tokens INTEGER NOT NULL DEFAULT 0,
                tool_call_count INTEGER NOT NULL DEFAULT 0,
                tool_names TEXT,
                text_preview TEXT,
                warnings TEXT,
                provider_response_id TEXT,
                duration_ms INTEGER NOT NULL DEFAULT 0,
                metadata TEXT,
                created_at TEXT NOT NULL
            )
        `
	// Usage records table for optimized usage statistics queries
	createUsageRecordsTable := `
            CREATE TABLE IF NOT EXISTS usage_records (
                id TEXT PRIMARY KEY,
                message_id TEXT NOT NULL,
                thread_id TEXT NOT NULL,
                model TEXT,
                provider_id TEXT,
                date TEXT NOT NULL,
                input_tokens INTEGER DEFAULT 0,
                output_tokens INTEGER DEFAULT 0,
                cached_input_tokens INTEGER DEFAULT 0,
                cache_write_input_tokens INTEGER DEFAULT 0,
                reasoning_tokens INTEGER DEFAULT 0,
                total_tokens INTEGER DEFAULT 0,
                timestamp TEXT NOT NULL,
                created_at TEXT NOT NULL,
                FOREIGN KEY (message_id) REFERENCES chat_messages(id) ON DELETE CASCADE,
                FOREIGN KEY (thread_id) REFERENCES chat_threads(id) ON DELETE CASCADE
            )
        `
	// Token usage with no chat message of its own (tool model, subagents,
	// vision). FK-free on purpose: deleting a thread must not erase spend.
	createAuxUsageRecordsTable := `
            CREATE TABLE IF NOT EXISTS aux_usage_records (
                id TEXT PRIMARY KEY,
                purpose TEXT NOT NULL,
                model TEXT,
                provider_id TEXT,
                thread_id TEXT,
                date TEXT NOT NULL,
                input_tokens INTEGER DEFAULT 0,
                output_tokens INTEGER DEFAULT 0,
                cached_input_tokens INTEGER DEFAULT 0,
                cache_write_input_tokens INTEGER DEFAULT 0,
                reasoning_tokens INTEGER DEFAULT 0,
                total_tokens INTEGER DEFAULT 0,
                timestamp TEXT NOT NULL,
                created_at TEXT NOT NULL
            )
        `
	// Usage migration status table for tracking background migration progress
	createUsageMigrationStatusTable := `
            CREATE TABLE IF NOT EXISTS usage_migration_status (
                id INTEGER PRIMARY KEY CHECK (id = 1),
                status TEXT NOT NULL DEFAULT 'pending',
                total_count INTEGER DEFAULT 0,
                migrated_count INTEGER DEFAULT 0,
                last_migrated_id TEXT,
                started_at TEXT,
                completed_at TEXT,
                error_message TEXT
            )
        `
	// ── Activity Recorder tables ─────────────────────────────
	createActivitySessionsTable := `
            CREATE TABLE IF NOT EXISTS activity_sessions (
                id TEXT PRIMARY KEY,
                started_at INTEGER NOT NULL,
                ended_at INTEGER,
                duration_ms INTEGER,
                trigger_kind TEXT NOT NULL DEFAULT 'idle',
                app_names TEXT NOT NULL DEFAULT '[]',
                event_count INTEGER NOT NULL DEFAULT 0,
                snapshot_count INTEGER NOT NULL DEFAULT 0,
                total_bytes INTEGER NOT NULL DEFAULT 0,
                analysis_status TEXT NOT NULL DEFAULT 'pending',
                analysis_title TEXT,
                analysis_description TEXT,
                analysis_model TEXT,
                analysis_error TEXT,
                analyzed_at INTEGER,
                worth_memory INTEGER NOT NULL DEFAULT 0,
                worth_knowledge INTEGER NOT NULL DEFAULT 0,
                is_meeting INTEGER NOT NULL DEFAULT 0,
                storage_tier TEXT NOT NULL DEFAULT 'hot',
                entities TEXT NOT NULL DEFAULT '{}',
                topics TEXT NOT NULL DEFAULT '[]',
                project TEXT,
                highlights TEXT NOT NULL DEFAULT '[]',
                analysis_attempts INTEGER NOT NULL DEFAULT 0,
                analysis_retry_at INTEGER,
                created_at INTEGER NOT NULL,
                updated_at INTEGER NOT NULL
            )
        `
	createActivityEventsTable := `
            CREATE TABLE IF NOT EXISTS activity_events (
                id TEXT PRIMARY KEY,
                session_id TEXT NOT NULL,
                timestamp INTEGER NOT NULL,
                kind TEXT NOT NULL,
                app_name TEXT,
                data TEXT NOT NULL DEFAULT '{}',
                created_at INTEGER NOT NULL,
                FOREIGN KEY (session_id) REFERENCES activity_sessions(id) ON DELETE CASCADE
            )
        `
	createActivitySnapshotsTable := `
            CREATE TABLE IF NOT EXISTS activity_snapshots (
                id TEXT PRIMARY KEY,
                session_id TEXT NOT NULL,
                timestamp INTEGER NOT NULL,
                file_path TEXT NOT NULL,
                width INTEGER NOT NULL DEFAULT 0,
                height INTEGER NOT NULL DEFAULT 0,
                size_bytes INTEGER NOT NULL DEFAULT 0,
                trigger TEXT NOT NULL DEFAULT 'heartbeat',
                app_name TEXT,
                window_title TEXT,
                hash_hex TEXT,
                histogram TEXT,
                diff_pct REAL,
                storage_tier TEXT NOT NULL DEFAULT 'hot',
                created_at INTEGER NOT NULL,
                FOREIGN KEY (session_id) REFERENCES activity_sessions(id) ON DELETE CASCADE
            )
        `
	createActivityOcrFramesTable := `
            CREATE TABLE IF NOT EXISTS activity_ocr_frames (
                id TEXT PRIMARY KEY,
                snapshot_id TEXT NOT NULL,
                session_id TEXT NOT NULL,
                text TEXT NOT NULL,
                char_count INTEGER NOT NULL DEFAULT 0,
                token_count INTEGER NOT NULL DEFAULT 0,
                embedding BLOB,
                embedding_model TEXT,
                embedding_dim INTEGER,
                created_at INTEGER NOT NULL,
                FOREIGN KEY (snapshot_id) REFERENCES activity_snapshots(id) ON DELETE CASCADE,
                FOREIGN KEY (session_id) REFERENCES activity_sessions(id) ON DELETE CASCADE
            )
        `
	createActivitySummariesTable := `
            CREATE TABLE IF NOT EXISTS activity_summaries (
                id TEXT PRIMARY KEY,
                kind TEXT NOT NULL,
                date_key TEXT NOT NULL,
                summary TEXT,
                stats TEXT NOT NULL DEFAULT '{}',
                model TEXT,
                is_partial INTEGER NOT NULL DEFAULT 1,
                created_at INTEGER NOT NULL,
                updated_at INTEGER NOT NULL,
                UNIQUE(kind, date_key)
            )
        `
	// Base indexes that don't depend on migrations
	createBaseIndexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_messages_thread_id ON chat_messages(thread_id)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_timestamp ON chat_messages(timestamp)`,
		// Covering index for versionInfo query - allows fetching id, slot_id, created_at without reading the main table (which contains large message JSON)
		`CREATE INDEX IF NOT EXISTS idx_messages_version_info ON chat_messages(thread_id, timestamp, id, slot_id, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_parent_id ON chat_messages(parent_id)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_slot_id ON chat_messages(slot_id)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_depth ON chat_messages(depth)`,
		`CREATE INDEX IF NOT EXISTS idx_threads_updated_at ON chat_threads(updated_at)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_missions_thread_root ON agent_missions(thread_id, root_message_id)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_missions_thread_id ON agent_missions(thread_id)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_missions_updated_at ON agent_missions(updated_at)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_runs_mission_id ON agent_runs(mission_id)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_runs_parent_run_id ON agent_runs(parent_run_id)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_runs_status ON agent_runs(status)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_handoffs_mission_id ON agent_handoffs(mission_id)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_handoffs_from_run_id ON agent_handoffs(from_run_id)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_handoffs_to_run_id ON agent_handoffs(to_run_id)`,
		`CREATE INDEX IF NOT EXISTS idx_providers_type ON providers(type)`,
		`CREATE INDEX IF NOT EXISTS idx_providers_enabled ON providers(enabled)`,
		`CREATE INDEX IF NOT EXISTS idx_provider_models_cache_provider_id ON provider_models_cache(provider_id)`,
		`CREATE INDEX IF NOT EXISTS idx_prompt_apps_enabled ON prompt_apps(enabled)`,
		`CREATE INDEX IF NOT EXISTS idx_prompt_apps_sort_order ON prompt_apps(sort_order)`,
		`CREATE INDEX IF NOT EXISTS idx_prompt_app_executions_prompt_app_id ON prompt_app_executions(prompt_app_id)`,
		`CREATE INDEX IF NOT EXISTS idx_prompt_app_executions_thread_id ON prompt_app_executions(thread_id)`,
		`CREATE INDEX IF NOT EXISTS idx_prompt_app_executions_created_at ON prompt_app_executions(created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_gallery_created_at ON gallery_images(created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_gallery_message_id ON gallery_images(message_id)`,
		`CREATE INDEX IF NOT EXISTS idx_mcp_servers_enabled ON mcp_servers(enabled)`,
		`CREATE INDEX IF NOT EXISTS idx_mcp_servers_registry_id ON mcp_servers(registry_id)`,
		`CREATE INDEX IF NOT EXISTS idx_workspaces_is_temporary ON workspaces(is_temporary)`,
		`CREATE INDEX IF NOT EXISTS idx_workspaces_show_in_list ON workspaces(show_in_list)`,
		`CREATE INDEX IF NOT EXISTS idx_prompts_sort_order ON prompts(sort_order)`,
		`CREATE INDEX IF NOT EXISTS idx_prompts_name ON prompts(name)`,
		`CREATE INDEX IF NOT EXISTS idx_skills_enabled ON skills(enabled)`,
		`CREATE INDEX IF NOT EXISTS idx_skills_path ON skills(path)`,
		`CREATE INDEX IF NOT EXISTS idx_plugins_enabled ON plugins(enabled)`,
		`CREATE INDEX IF NOT EXISTS idx_plugins_source ON plugins(source)`,
		`CREATE INDEX IF NOT EXISTS idx_plugin_permissions_plugin_id ON plugin_permissions(plugin_id)`,
		`CREATE INDEX IF NOT EXISTS idx_mcp_oauth_tokens_server_id ON mcp_oauth_tokens(server_id)`,
		`CREATE INDEX IF NOT EXISTS idx_custom_themes_name ON custom_themes(name)`,
		`CREATE INDEX IF NOT EXISTS idx_custom_themes_type ON custom_themes(type)`,
		// Usage records indexes for fast aggregation queries
		`CREATE INDEX IF NOT EXISTS idx_usage_records_date ON usage_records(date)`,
		`CREATE INDEX IF NOT EXISTS idx_usage_records_model_date ON usage_records(model, date)`,
		`CREATE INDEX IF NOT EXISTS idx_usage_records_provider_date ON usage_records(provider_id, date)`,
		`CREATE INDEX IF NOT EXISTS idx_usage_records_message_id ON usage_records(message_id)`,
		`CREATE INDEX IF NOT EXISTS idx_usage_records_thread_id ON usage_records(thread_id)`,
		`CREATE INDEX IF NOT EXISTS idx_aux_usage_records_date ON aux_usage_records(date)`,
		`CREATE INDEX IF NOT EXISTS idx_aux_usage_records_model_date ON aux_usage_records(model, date)`,
		`CREATE INDEX IF NOT EXISTS idx_aux_usage_records_provider_date ON aux_usage_records(provider_id, date)`,
		// Agent operation tracing indexes
		`CREATE INDEX IF NOT EXISTS idx_agent_op_traces_message ON agent_op_traces(message_id)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_op_traces_thread ON agent_op_traces(thread_id, started_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_op_traces_status ON agent_op_traces(status)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_op_trace_steps_op ON agent_op_trace_steps(op_id, seq)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_op_trace_steps_thread ON agent_op_trace_steps(thread_id)`,
		// Activity Recorder indexes
		`CREATE INDEX IF NOT EXISTS idx_activity_sessions_started_at ON activity_sessions(started_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_sessions_ended_at ON activity_sessions(ended_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_sessions_analysis_status ON activity_sessions(analysis_status)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_sessions_storage_tier ON activity_sessions(storage_tier)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_events_session ON activity_events(session_id, timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_events_kind ON activity_events(kind)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_snapshots_session ON activity_snapshots(session_id, timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_snapshots_storage_tier ON activity_snapshots(storage_tier)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_ocr_frames_session ON activity_ocr_frames(session_id)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_ocr_frames_snapshot ON activity_ocr_frames(snapshot_id)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_ocr_frames_embedding_null ON activity_ocr_frames(session_id) WHERE embedding IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_activity_summaries_date ON activity_summaries(kind, date_key)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_sessions_project ON activity_sessions(project)`,
	}
	return []string{
		`
            CREATE TABLE IF NOT EXISTS secrets (
                name TEXT PRIMARY KEY,
                encrypted_value TEXT NOT NULL,
                note TEXT,
                env INTEGER NOT NULL DEFAULT 1,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )
        `,
		createThreadsTable,
		createMessagesTable,
		createSettingsTable,
		createAgentMissionsTable,
		createAgentRunsTable,
		createAgentHandoffsTable,
		createMissionSprintsTable,
		createSprintContractsTable,
		createSprintEvaluationsTable,
		createProvidersTable,
		createModelCapabilitiesCacheTable,
		createProviderModelsCacheTable,
		createThreadDiffStatsCacheTable,
		createToolGroupSummariesTable,
		createPromptAppsTable,
		createPromptAppExecutionsTable,
		createGalleryImagesTable,
		createMCPServersTable,
		createWorkspacesTable,
		createRemoteHostsTable,
		createEmailAccountsTable,
		createInboxItemsTable,
		`CREATE INDEX IF NOT EXISTS idx_inbox_items_account_status ON inbox_items(account_id, status)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_inbox_items_message ON inbox_items(account_id, message_id)`,
		createPromptsTable,
		createSkillsTable,
		createPluginsTable,
		createPluginPermissionsTable,
		createMCPOAuthTokensTable,
		createCustomThemesTable,
		createThreadLabelsTable,
		createChannelMappingsTable,
		createMigrationsTable,
		createUsageRecordsTable,
		createAuxUsageRecordsTable,
		createUsageMigrationStatusTable,
		createActivitySessionsTable,
		createActivityEventsTable,
		createActivitySnapshotsTable,
		createActivityOcrFramesTable,
		createActivitySummariesTable,
		createAgentOpTracesTable,
		createAgentOpTraceStepsTable,
	}, createBaseIndexes
}
