package schema

// ordinaryFreshDDL is the prospective, source-reviewed ordinary schema
// extension to freshBaseSchemaDDL. No production startup caller uses it.
// Keep the literal plan separate from createTables: the legacy migration
// order, conditional data repairs, migrations, and startup optimizations
// remain untouched. A future reviewed owner may execute only the entire
// ordinary plan + separately reviewed FTS/memory/bootstrap markers in a
// single owned-fresh transaction, never against an existing profile.
//
// laterTables are the 27 common ordinary CREATE TABLE declarations from
// tables.go / DatabaseService.createTables. referenceDDL is the three
// existing exact Go/Node reference schema constants (7 tables, 10 indexes,
// 8 schema triggers; declaring a trigger does not process any existing
// corpus). addColumns contains only the 67 common static ADD COLUMN
// statements absent from those fresh CREATE definitions. The 25 already
// present declarations, including the original gallery_images.thread_title
// NOT NULL/no-default shape, are not rerun as legacy ALTERs.
//
// extraIndexes are the 45 final named ordinary indexes shared by the Go
// schema/startup sources and Node code, including static ordinary
// performance indexes whose original startup methods may run lazily.
// The plan does NOT apply those startup methods, ANALYZE, repairs, inserts,
// memory/vec0, old FTS, contentless/map conversion, scratch tables, or
// independent-profile completion markers. It is not app-ready evidence.
type ordinaryFreshDDL struct {
	laterTables, addColumns, extraIndexes, referenceDDL []string
}

func freshOrdinarySchemaDDL() ordinaryFreshDDL {
	return ordinaryFreshDDL{
		laterTables: []string{
			`CREATE TABLE IF NOT EXISTS reference_links (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                from_uri TEXT NOT NULL,
                to_uri TEXT NOT NULL,
                to_kind TEXT NOT NULL,
                label TEXT,
                thread_id TEXT,
                message_id TEXT,
                slot_id TEXT,
                role TEXT,
                source TEXT NOT NULL DEFAULT 'message',
                created_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS reference_snippets (
                id TEXT PRIMARY KEY,
                thread_id TEXT NOT NULL,
                message_id TEXT,
                slot_id TEXT,
                text TEXT NOT NULL,
                text_hash TEXT NOT NULL,
                title TEXT,
                created_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS scratch_references (
                id TEXT PRIMARY KEY,
                kind TEXT NOT NULL,
                label TEXT NOT NULL,
                payload TEXT NOT NULL DEFAULT '{}',
                thread_id TEXT,
                workspace_id TEXT,
                created_at TEXT NOT NULL,
                expires_at TEXT,
                expired_at TEXT,
                reminded_at TEXT,
                promoted_uri TEXT,
                cited_at TEXT
            )`,
			`CREATE TABLE IF NOT EXISTS turn_contexts (
                message_id TEXT PRIMARY KEY,
                thread_id TEXT NOT NULL,
                memory TEXT NOT NULL,
                dynamic TEXT NOT NULL,
                created_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS thread_trash (
                thread_id TEXT PRIMARY KEY,
                title TEXT NOT NULL,
                workspace_id TEXT,
                artifact_workspace_id TEXT,
                message_count INTEGER NOT NULL DEFAULT 0,
                deleted_at TEXT NOT NULL,
                payload TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS crystal_terms (
                id TEXT PRIMARY KEY,
                term TEXT NOT NULL,
                status TEXT NOT NULL DEFAULT 'latent',
                count INTEGER NOT NULL DEFAULT 0,
                turn_ids TEXT NOT NULL DEFAULT '[]',
                thread_ids TEXT NOT NULL DEFAULT '[]',
                days TEXT NOT NULL DEFAULT '[]',
                occurrences TEXT NOT NULL DEFAULT '[]',
                crystal_id TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS crystals (
                id TEXT PRIMARY KEY,
                origin TEXT NOT NULL,
                stage TEXT NOT NULL DEFAULT 'candidate',
                name TEXT NOT NULL,
                type TEXT,
                dormant INTEGER NOT NULL DEFAULT 0,
                slot INTEGER,
                term_id TEXT,
                checklist TEXT NOT NULL DEFAULT '{}',
                notified INTEGER NOT NULL DEFAULT 0,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL,
                formal_at TEXT
            )`,
			`CREATE TABLE IF NOT EXISTS crystal_bundles (
                id TEXT PRIMARY KEY,
                name TEXT,
                thread_id TEXT NOT NULL,
                anchor_ids TEXT NOT NULL,
                created_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS crystal_materials (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                crystal_id TEXT NOT NULL,
                kind TEXT NOT NULL,
                ref TEXT NOT NULL,
                source TEXT NOT NULL,
                created_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS crystal_processed_anchors (
                anchor_id TEXT PRIMARY KEY,
                processed_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS thread_briefs (
                thread_id TEXT PRIMARY KEY,
                brief TEXT NOT NULL,
                content_hash TEXT NOT NULL,
                material_len INTEGER NOT NULL DEFAULT 0,
                user_turns INTEGER NOT NULL DEFAULT 0,
                model TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS thread_brief_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
			`CREATE TABLE IF NOT EXISTS project_suggestions (
                id TEXT PRIMARY KEY,
                kind TEXT NOT NULL,
                workspace_id TEXT,
                thread_ids TEXT NOT NULL DEFAULT '[]',
                draft TEXT NOT NULL,
                reason TEXT NOT NULL DEFAULT '',
                status TEXT NOT NULL DEFAULT 'open',
                signature TEXT NOT NULL,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS mobile_push_devices (
                token TEXT PRIMARY KEY,
                platform TEXT NOT NULL DEFAULT 'ios',
                environment TEXT NOT NULL DEFAULT 'production',
                device_name TEXT,
                app_version TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS mobile_revoked_devices (
                key TEXT PRIMARY KEY,
                device_name TEXT,
                revoked_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS tool_approval_grants (
                policy_key TEXT PRIMARY KEY,
                thread_id TEXT NOT NULL,
                granted_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS computer_use_app_approvals (
                bundle_id TEXT PRIMARY KEY,
                app_name TEXT,
                approved_at TEXT,
                revoked_at TEXT,
                use_count INTEGER NOT NULL DEFAULT 0,
                last_used_at TEXT
            )`,
			`CREATE TABLE IF NOT EXISTS computer_use_action_log (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                logged_at TEXT NOT NULL,
                tool_name TEXT NOT NULL,
                bundle_id TEXT,
                pid INTEGER,
                args_json TEXT NOT NULL,
                duration_ms INTEGER NOT NULL,
                screenshot_sha TEXT,
                error_code TEXT
            )`,
			`CREATE TABLE IF NOT EXISTS gallery_hidden (id TEXT PRIMARY KEY, hidden_at TEXT NOT NULL)`,
			`CREATE TABLE IF NOT EXISTS gallery_cache_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
			`CREATE TABLE IF NOT EXISTS bots (
                id TEXT PRIMARY KEY,
                slug TEXT NOT NULL UNIQUE,
                name TEXT NOT NULL,
                avatar TEXT,
                color TEXT NOT NULL DEFAULT '#6366f1',
                description TEXT NOT NULL DEFAULT '',
                is_default INTEGER NOT NULL DEFAULT 0,
                soul_path TEXT NOT NULL,
                dm_thread_id TEXT,
                model TEXT,
                reasoning_effort TEXT,
                workspace_id TEXT REFERENCES workspaces(id) ON DELETE SET NULL,
                skill_ids TEXT,
                permissions TEXT,
                daily_budget_usd REAL,
                proactive INTEGER NOT NULL DEFAULT 0,
                routing TEXT,
                channel_config TEXT,
                enabled INTEGER NOT NULL DEFAULT 1,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS bot_rooms (
                thread_id TEXT PRIMARY KEY REFERENCES chat_threads(id) ON DELETE CASCADE,
                title TEXT NOT NULL,
                description TEXT NOT NULL DEFAULT '',
                mode TEXT NOT NULL DEFAULT 'lead',
                lead_bot_id TEXT REFERENCES bots(id) ON DELETE SET NULL,
                max_consecutive_turns INTEGER NOT NULL DEFAULT 8,
                budget_usd REAL,
                spent_usd REAL NOT NULL DEFAULT 0,
                paused INTEGER NOT NULL DEFAULT 0,
                pause_reason TEXT,
                active_goal_id TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS bot_room_members (
                room_thread_id TEXT NOT NULL REFERENCES bot_rooms(thread_id) ON DELETE CASCADE,
                bot_id TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
                role TEXT NOT NULL DEFAULT 'member',
                joined_at TEXT NOT NULL,
                PRIMARY KEY (room_thread_id, bot_id)
            )`,
			`CREATE TABLE IF NOT EXISTS bot_goals (
                id TEXT PRIMARY KEY,
                room_thread_id TEXT NOT NULL REFERENCES bot_rooms(thread_id) ON DELETE CASCADE,
                title TEXT NOT NULL,
                objective TEXT NOT NULL,
                acceptance_criteria TEXT NOT NULL DEFAULT '[]',
                decisions TEXT NOT NULL DEFAULT '[]',
                status TEXT NOT NULL DEFAULT 'planning',
                lead_bot_id TEXT,
                approval_id TEXT,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS bot_goal_tasks (
                id TEXT PRIMARY KEY,
                goal_id TEXT NOT NULL REFERENCES bot_goals(id) ON DELETE CASCADE,
                title TEXT NOT NULL,
                description TEXT NOT NULL,
                owner_bot_id TEXT NOT NULL,
                depends_on TEXT NOT NULL DEFAULT '[]',
                status TEXT NOT NULL DEFAULT 'todo',
                run_id TEXT,
                run_thread_id TEXT,
                herdr_pane_id TEXT,
                result_summary TEXT,
                artifacts TEXT NOT NULL DEFAULT '[]',
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL
            )`,
			`CREATE TABLE IF NOT EXISTS bot_group_memberships (
                id TEXT PRIMARY KEY,
                bot_id TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
                target_kind TEXT NOT NULL,
                platform TEXT NOT NULL,
                target_id TEXT NOT NULL,
                target_name TEXT,
                mode TEXT NOT NULL DEFAULT 'on_mention',
                enabled INTEGER NOT NULL DEFAULT 1,
                created_at TEXT NOT NULL,
                updated_at TEXT NOT NULL,
                UNIQUE (bot_id, target_kind, platform, target_id)
            )`,
			`CREATE TABLE IF NOT EXISTS preview_servers (
                    id TEXT PRIMARY KEY,
                    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
                    port INTEGER NOT NULL,
                    project_type TEXT NOT NULL,
                    command TEXT NOT NULL,
                    pid INTEGER,
                    status TEXT NOT NULL DEFAULT 'stopped',
                    last_error TEXT,
                    created_at TEXT NOT NULL,
                    updated_at TEXT NOT NULL
                )`,
		},
		addColumns: []string{
			`ALTER TABLE mobile_push_devices ADD COLUMN device_id TEXT`,
			`ALTER TABLE mobile_push_devices ADD COLUMN notify_prefs TEXT`,
			`ALTER TABLE chat_messages ADD COLUMN parent_tool_call_id TEXT`,
			`ALTER TABLE chat_threads ADD COLUMN fast_mode INTEGER`,
			`ALTER TABLE chat_threads ADD COLUMN prompt_app_id TEXT REFERENCES prompt_apps(id) ON DELETE SET NULL`,
			`ALTER TABLE prompt_apps ADD COLUMN tools TEXT`,
			`ALTER TABLE prompt_apps ADD COLUMN reasoning_effort TEXT`,
			`ALTER TABLE prompt_apps ADD COLUMN expects_image_result INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE prompt_apps ADD COLUMN is_incognito INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE prompt_apps ADD COLUMN window_width INTEGER`,
			`ALTER TABLE prompt_apps ADD COLUMN window_height INTEGER`,
			`ALTER TABLE prompt_apps ADD COLUMN font_size INTEGER`,
			`ALTER TABLE chat_threads ADD COLUMN tools TEXT`,
			`ALTER TABLE chat_threads ADD COLUMN is_favorited INTEGER DEFAULT 0`,
			`ALTER TABLE chat_threads ADD COLUMN is_incognito INTEGER DEFAULT 0`,
			`ALTER TABLE chat_threads ADD COLUMN is_favorite_pinned INTEGER DEFAULT 0`,
			`ALTER TABLE chat_threads ADD COLUMN favorite_pinned_order INTEGER`,
			`ALTER TABLE chat_threads ADD COLUMN sidebar_pin_slot INTEGER`,
			`ALTER TABLE chat_threads ADD COLUMN enable_artifacts INTEGER DEFAULT 0`,
			`ALTER TABLE chat_threads ADD COLUMN workspace_id TEXT REFERENCES workspaces(id) ON DELETE SET NULL`,
			`ALTER TABLE chat_threads ADD COLUMN artifact_workspace_id TEXT REFERENCES workspaces(id) ON DELETE SET NULL`,
			`ALTER TABLE chat_threads ADD COLUMN skill_ids TEXT`,
			`ALTER TABLE chat_threads ADD COLUMN tools_compact_view INTEGER`,
			`ALTER TABLE chat_threads ADD COLUMN parent_thread_id TEXT`,
			`ALTER TABLE workspaces ADD COLUMN is_worktree INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE workspaces ADD COLUMN parent_workspace_id TEXT`,
			`ALTER TABLE workspaces ADD COLUMN worktree_branch TEXT`,
			`ALTER TABLE workspaces ADD COLUMN auto_worktree INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE workspaces ADD COLUMN auto_worktree_base_branch TEXT`,
			`ALTER TABLE workspaces ADD COLUMN pr_number INTEGER`,
			`ALTER TABLE workspaces ADD COLUMN pr_url TEXT`,
			`ALTER TABLE workspaces ADD COLUMN pr_state TEXT`,
			`ALTER TABLE workspaces ADD COLUMN pr_base_branch TEXT`,
			`ALTER TABLE workspaces ADD COLUMN is_session INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE providers ADD COLUMN is_response_api INTEGER DEFAULT 0`,
			`ALTER TABLE providers ADD COLUMN acp_command TEXT`,
			`ALTER TABLE providers ADD COLUMN acp_args TEXT`,
			`ALTER TABLE providers ADD COLUMN acp_mcp_server_ids TEXT`,
			`ALTER TABLE providers ADD COLUMN acp_auth_method_id TEXT`,
			`ALTER TABLE providers ADD COLUMN acp_api_provider_id TEXT`,
			`ALTER TABLE providers ADD COLUMN acp_model_mapping TEXT`,
			`ALTER TABLE providers ADD COLUMN use_max_completion_tokens INTEGER DEFAULT 0`,
			`ALTER TABLE providers ADD COLUMN api_format TEXT`,
			`ALTER TABLE providers ADD COLUMN custom_headers TEXT`,
			`ALTER TABLE providers ADD COLUMN copilot_account_id TEXT`,
			`ALTER TABLE providers ADD COLUMN icon TEXT`,
			`ALTER TABLE providers ADD COLUMN key_routes TEXT`,
			`ALTER TABLE providers ADD COLUMN acp_env TEXT`,
			`ALTER TABLE providers ADD COLUMN image_generation_mode TEXT DEFAULT 'sync'`,
			`ALTER TABLE agent_missions ADD COLUMN harness_mode TEXT`,
			`ALTER TABLE agent_missions ADD COLUMN spec_artifact_path TEXT`,
			`ALTER TABLE agent_missions ADD COLUMN max_iterations INTEGER`,
			`ALTER TABLE agent_missions ADD COLUMN current_phase TEXT`,
			`ALTER TABLE agent_missions ADD COLUMN current_sprint_id TEXT`,
			`ALTER TABLE agent_runs ADD COLUMN harness_role TEXT`,
			`ALTER TABLE agent_runs ADD COLUMN sprint_id TEXT`,
			`ALTER TABLE agent_runs ADD COLUMN attempt_number INTEGER`,
			`ALTER TABLE workspaces ADD COLUMN remote_host_id TEXT`,
			`ALTER TABLE workspaces ADD COLUMN pinned_references TEXT`,
			`ALTER TABLE workspaces ADD COLUMN project_card TEXT`,
			`ALTER TABLE workspaces ADD COLUMN project_config TEXT`,
			`ALTER TABLE workspaces ADD COLUMN archived_at TEXT`,
			`ALTER TABLE workspaces ADD COLUMN icon TEXT`,
			`ALTER TABLE workspaces ADD COLUMN additional_paths TEXT`,
			`ALTER TABLE channel_mappings ADD COLUMN attached INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE bots ADD COLUMN sort_order INTEGER`,
			`ALTER TABLE providers ADD COLUMN available_models TEXT NOT NULL DEFAULT '[]'`,
		},
		extraIndexes: []string{
			`CREATE INDEX IF NOT EXISTS idx_reference_links_to ON reference_links (to_uri, created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_reference_links_from ON reference_links (from_uri)`,
			`CREATE INDEX IF NOT EXISTS idx_reference_links_message ON reference_links (message_id)`,
			`CREATE INDEX IF NOT EXISTS idx_reference_links_thread ON reference_links (thread_id)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_reference_links_unique ON reference_links (from_uri, to_uri, source)`,
			`CREATE INDEX IF NOT EXISTS idx_reference_snippets_thread ON reference_snippets (thread_id, created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_scratch_references_expires ON scratch_references (expired_at, expires_at)`,
			`CREATE INDEX IF NOT EXISTS idx_turn_contexts_thread ON turn_contexts (thread_id)`,
			`CREATE INDEX IF NOT EXISTS idx_thread_trash_deleted ON thread_trash (deleted_at)`,
			`CREATE INDEX IF NOT EXISTS idx_crystal_terms_status ON crystal_terms (status, updated_at)`,
			`CREATE INDEX IF NOT EXISTS idx_crystals_stage ON crystals (stage, dormant, updated_at)`,
			`CREATE INDEX IF NOT EXISTS idx_crystal_materials_crystal ON crystal_materials (crystal_id, created_at)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_crystal_materials_unique ON crystal_materials (crystal_id, kind, ref)`,
			`CREATE INDEX IF NOT EXISTS idx_thread_briefs_updated ON thread_briefs (updated_at)`,
			`CREATE INDEX IF NOT EXISTS idx_project_suggestions_status ON project_suggestions (status, updated_at)`,
			`CREATE INDEX IF NOT EXISTS idx_tool_approval_grants_thread ON tool_approval_grants (thread_id)`,
			`CREATE INDEX IF NOT EXISTS idx_cu_action_log_bundle_time ON computer_use_action_log (bundle_id, logged_at)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_chat_messages_id ON chat_messages(id)`,
			`CREATE INDEX IF NOT EXISTS idx_bots_slug ON bots(slug)`,
			`CREATE INDEX IF NOT EXISTS idx_bots_dm_thread ON bots(dm_thread_id)`,
			`CREATE INDEX IF NOT EXISTS idx_bot_room_members_bot ON bot_room_members(bot_id)`,
			`CREATE INDEX IF NOT EXISTS idx_bot_goals_room ON bot_goals(room_thread_id)`,
			`CREATE INDEX IF NOT EXISTS idx_bot_goal_tasks_goal ON bot_goal_tasks(goal_id)`,
			`CREATE INDEX IF NOT EXISTS idx_bot_group_memberships_target ON bot_group_memberships(target_kind, platform, target_id)`,
			`CREATE INDEX IF NOT EXISTS idx_bot_group_memberships_bot ON bot_group_memberships(bot_id)`,
			`CREATE INDEX IF NOT EXISTS idx_messages_sent_time_sources ON chat_messages(created_at, thread_id, id, parent_tool_call_id)`,
			`CREATE INDEX IF NOT EXISTS idx_threads_prompt_app_id ON chat_threads(prompt_app_id)`,
			`CREATE INDEX IF NOT EXISTS idx_threads_workspace_id ON chat_threads(workspace_id)`,
			`CREATE INDEX IF NOT EXISTS idx_threads_artifact_workspace_id ON chat_threads(artifact_workspace_id)`,
			`CREATE INDEX IF NOT EXISTS idx_preview_servers_workspace_id ON preview_servers(workspace_id)`,
			`CREATE INDEX IF NOT EXISTS idx_activity_snapshots_tier_time ON activity_snapshots(storage_tier, timestamp)`,
			`CREATE INDEX IF NOT EXISTS idx_activity_snapshots_session_created ON activity_snapshots(session_id, created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_activity_sessions_id_lower ON activity_sessions(LOWER(id))`,
			`CREATE INDEX IF NOT EXISTS idx_activity_ocr_frames_embedded_time ON activity_ocr_frames(created_at DESC) WHERE embedding IS NOT NULL`,
			`CREATE INDEX IF NOT EXISTS idx_activity_ocr_frames_session_created ON activity_ocr_frames(session_id, created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_aux_usage_records_timestamp ON aux_usage_records(timestamp)`,
			`CREATE INDEX IF NOT EXISTS idx_aux_usage_records_created_at ON aux_usage_records(created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_usage_records_timestamp ON usage_records(timestamp)`,
			`CREATE INDEX IF NOT EXISTS idx_agent_op_trace_steps_created_at ON agent_op_trace_steps(created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_model_capabilities_cache_updated_at ON model_capabilities_cache(updated_at)`,
			`CREATE INDEX IF NOT EXISTS idx_channel_mappings_thread_active ON channel_mappings(thread_id, is_active)`,
			`CREATE INDEX IF NOT EXISTS idx_channel_mappings_platform_chat_user ON channel_mappings(platform, external_chat_id, external_user_id)`,
			`CREATE INDEX IF NOT EXISTS idx_channel_mappings_ext_chat_active ON channel_mappings(external_chat_id, is_active)`,
			`CREATE INDEX IF NOT EXISTS idx_threads_workspace_updated ON chat_threads(workspace_id, updated_at)`,
			`CREATE INDEX IF NOT EXISTS idx_activity_events_session_kind_ts ON activity_events(session_id, kind, timestamp, app_name)`,
		},
		referenceDDL: []string{
			temporalIndexMigration,
			timeCluesMigration,
			teamTimeCluesMigration,
		},
	}
}
