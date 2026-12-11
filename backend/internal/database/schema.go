package database

import (
	"context"
	"fmt"
	"time"
)

const CurrentSchemaVersion = 1

type migration struct {
	Version    int
	Name       string
	Statements []string
}

var migrations = []migration{
	{
		Version: 1,
		Name:    "huabutv_canvas_v1_core_kernel",
		Statements: []string{
			`CREATE TABLE IF NOT EXISTS global_configs (
				domain_key VARCHAR(64) PRIMARY KEY,
				value_json TEXT NOT NULL,
				revision BIGINT NOT NULL DEFAULT 1,
				updated_by VARCHAR(64) NOT NULL DEFAULT '',
				updated_at TIMESTAMP NOT NULL
			)`,
			`CREATE TABLE IF NOT EXISTS users (
				id VARCHAR(64) PRIMARY KEY,
				username VARCHAR(64) NOT NULL UNIQUE,
				email VARCHAR(160) NOT NULL DEFAULT '',
				display_name VARCHAR(120) NOT NULL DEFAULT '',
				password_hash TEXT NOT NULL,
				role VARCHAR(32) NOT NULL DEFAULT 'user',
				status VARCHAR(32) NOT NULL DEFAULT 'active',
				avatar_url TEXT NOT NULL DEFAULT '',
				last_checkin_date VARCHAR(16) NOT NULL DEFAULT '',
				last_login_at TIMESTAMP,
				created_at TIMESTAMP NOT NULL,
				updated_at TIMESTAMP NOT NULL
			)`,
			`CREATE TABLE IF NOT EXISTS sessions (
				token_hash VARCHAR(128) PRIMARY KEY,
				user_id VARCHAR(64) NOT NULL,
				ip VARCHAR(64) NOT NULL DEFAULT '',
				user_agent TEXT NOT NULL DEFAULT '',
				expires_at TIMESTAMP NOT NULL,
				created_at TIMESTAMP NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id)`,
			`CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at)`,
			`CREATE TABLE IF NOT EXISTS credit_accounts (
				user_id VARCHAR(64) PRIMARY KEY,
				balance_microcredits BIGINT NOT NULL DEFAULT 0,
				frozen_microcredits BIGINT NOT NULL DEFAULT 0,
				updated_at TIMESTAMP NOT NULL
			)`,
			`CREATE TABLE IF NOT EXISTS credit_ledger (
				id VARCHAR(64) PRIMARY KEY,
				user_id VARCHAR(64) NOT NULL,
				delta_microcredits BIGINT NOT NULL,
				balance_after BIGINT NOT NULL,
				kind VARCHAR(48) NOT NULL,
				ref_id VARCHAR(128) NOT NULL DEFAULT '',
				summary TEXT NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_credit_ledger_user_created ON credit_ledger(user_id, created_at DESC)`,
			`CREATE TABLE IF NOT EXISTS billing_orders (
				id VARCHAR(64) PRIMARY KEY,
				user_id VARCHAR(64) NOT NULL,
				idempotency_key VARCHAR(160) NOT NULL,
				task_id VARCHAR(64) NOT NULL DEFAULT '',
				reserved_microcredits BIGINT NOT NULL DEFAULT 0,
				settled_microcredits BIGINT NOT NULL DEFAULT 0,
				status VARCHAR(32) NOT NULL DEFAULT 'reserved',
				summary TEXT NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL,
				updated_at TIMESTAMP NOT NULL,
				UNIQUE(user_id, idempotency_key)
			)`,
			`CREATE TABLE IF NOT EXISTS channels (
				id VARCHAR(64) PRIMARY KEY,
				name VARCHAR(120) NOT NULL,
				base_url TEXT NOT NULL,
				api_key_enc TEXT NOT NULL DEFAULT '',
				proxy_url TEXT NOT NULL DEFAULT '',
				headers_json TEXT NOT NULL DEFAULT '{}',
				enabled BOOLEAN NOT NULL DEFAULT TRUE,
				created_at TIMESTAMP NOT NULL,
				updated_at TIMESTAMP NOT NULL
			)`,
			`CREATE TABLE IF NOT EXISTS protocol_packages (
				id VARCHAR(96) PRIMARY KEY,
				name VARCHAR(120) NOT NULL,
				version VARCHAR(32) NOT NULL DEFAULT '1.0.0',
				capability VARCHAR(32) NOT NULL,
				manifest_json TEXT NOT NULL,
				builtin BOOLEAN NOT NULL DEFAULT FALSE,
				enabled BOOLEAN NOT NULL DEFAULT TRUE,
				sha256 VARCHAR(64) NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL,
				updated_at TIMESTAMP NOT NULL
			)`,
			`CREATE TABLE IF NOT EXISTS channel_models (
				id VARCHAR(64) PRIMARY KEY,
				channel_id VARCHAR(64) NOT NULL,
				model_key VARCHAR(160) NOT NULL,
				display_name VARCHAR(160) NOT NULL,
				capability VARCHAR(32) NOT NULL,
				protocol_id VARCHAR(96) NOT NULL,
				price_microcredits BIGINT NOT NULL DEFAULT 0,
				pricing_json TEXT NOT NULL DEFAULT '{}',
				enabled BOOLEAN NOT NULL DEFAULT TRUE,
				sort_order INT NOT NULL DEFAULT 100,
				created_at TIMESTAMP NOT NULL,
				updated_at TIMESTAMP NOT NULL,
				UNIQUE(channel_id, model_key)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_channel_models_cap_enabled ON channel_models(capability, enabled, sort_order)`,
			`CREATE TABLE IF NOT EXISTS tasks (
				id VARCHAR(64) PRIMARY KEY,
				user_id VARCHAR(64) NOT NULL,
				idempotency_key VARCHAR(160) NOT NULL,
				capability VARCHAR(32) NOT NULL,
				channel_id VARCHAR(64) NOT NULL DEFAULT '',
				model_key VARCHAR(160) NOT NULL DEFAULT '',
				protocol_id VARCHAR(96) NOT NULL DEFAULT '',
				status VARCHAR(32) NOT NULL DEFAULT 'queued',
				progress INT NOT NULL DEFAULT 0,
				prompt TEXT NOT NULL DEFAULT '',
				input_json TEXT NOT NULL DEFAULT '{}',
				result_json TEXT NOT NULL DEFAULT '{}',
				error_msg TEXT NOT NULL DEFAULT '',
				provider_task_id VARCHAR(160) NOT NULL DEFAULT '',
				billing_order_id VARCHAR(64) NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL,
				updated_at TIMESTAMP NOT NULL,
				completed_at TIMESTAMP,
				UNIQUE(user_id, idempotency_key)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_tasks_user_status ON tasks(user_id, status)`,
			`CREATE INDEX IF NOT EXISTS idx_tasks_user_created ON tasks(user_id, created_at DESC)`,
			`CREATE TABLE IF NOT EXISTS assets (
				id VARCHAR(64) PRIMARY KEY,
				user_id VARCHAR(64) NOT NULL,
				folder VARCHAR(120) NOT NULL DEFAULT 'default',
				name VARCHAR(255) NOT NULL,
				kind VARCHAR(32) NOT NULL,
				mime_type VARCHAR(128) NOT NULL,
				size_bytes BIGINT NOT NULL DEFAULT 0,
				storage_driver VARCHAR(32) NOT NULL DEFAULT 'local',
				storage_key TEXT NOT NULL,
				public_url TEXT NOT NULL DEFAULT '',
				sha256 VARCHAR(64) NOT NULL DEFAULT '',
				width INT NOT NULL DEFAULT 0,
				height INT NOT NULL DEFAULT 0,
				created_at TIMESTAMP NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_assets_user_created ON assets(user_id, created_at DESC)`,
			`CREATE TABLE IF NOT EXISTS canvas_projects (
				id VARCHAR(64) PRIMARY KEY,
				user_id VARCHAR(64) NOT NULL,
				title VARCHAR(160) NOT NULL,
				description TEXT NOT NULL DEFAULT '',
				revision BIGINT NOT NULL DEFAULT 1,
				snapshot_json TEXT NOT NULL DEFAULT '{}',
				thumbnail_url TEXT NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL,
				updated_at TIMESTAMP NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_canvas_projects_user_updated ON canvas_projects(user_id, updated_at DESC)`,
			`CREATE TABLE IF NOT EXISTS kernel_extensions (
				id VARCHAR(64) PRIMARY KEY,
				name VARCHAR(120) NOT NULL,
				version VARCHAR(32) NOT NULL DEFAULT '1.0.0',
				kind VARCHAR(32) NOT NULL,
				base_url TEXT NOT NULL DEFAULT '',
				secret_enc TEXT NOT NULL DEFAULT '',
				manifest_json TEXT NOT NULL DEFAULT '{}',
				permissions_json TEXT NOT NULL DEFAULT '[]',
				enabled BOOLEAN NOT NULL DEFAULT TRUE,
				health_status VARCHAR(32) NOT NULL DEFAULT 'unknown',
				last_health_at TIMESTAMP,
				created_at TIMESTAMP NOT NULL,
				updated_at TIMESTAMP NOT NULL
			)`,
			`CREATE TABLE IF NOT EXISTS audit_logs (
				id VARCHAR(64) PRIMARY KEY,
				actor_id VARCHAR(64) NOT NULL,
				action VARCHAR(96) NOT NULL,
				target_type VARCHAR(64) NOT NULL DEFAULT '',
				target_id VARCHAR(128) NOT NULL DEFAULT '',
				summary TEXT NOT NULL DEFAULT '',
				ip VARCHAR(64) NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_audit_logs_created ON audit_logs(created_at DESC)`,
			`CREATE TABLE IF NOT EXISTS api_call_logs (
				id VARCHAR(64) PRIMARY KEY,
				user_id VARCHAR(64) NOT NULL DEFAULT '',
				channel_id VARCHAR(64) NOT NULL DEFAULT '',
				model_key VARCHAR(160) NOT NULL DEFAULT '',
				capability VARCHAR(32) NOT NULL DEFAULT '',
				provider_request_id VARCHAR(160) NOT NULL DEFAULT '',
				status VARCHAR(32) NOT NULL DEFAULT '',
				status_code INT NOT NULL DEFAULT 0,
				latency_ms BIGINT NOT NULL DEFAULT 0,
				error_msg TEXT NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_api_logs_channel_model_created ON api_call_logs(channel_id, model_key, created_at DESC)`,
			`CREATE INDEX IF NOT EXISTS idx_api_logs_provider_req ON api_call_logs(provider_request_id)`,
		},
	},
}

// Migrate applies missing schema migrations using a single batch SELECT for version verification.
func (d *DB) Migrate(ctx context.Context) error {
	if _, err := d.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INT PRIMARY KEY,
		name VARCHAR(120) NOT NULL,
		applied_at TIMESTAMP NOT NULL
	)`); err != nil {
		return err
	}

	applied := make(map[int]string)
	rows, err := d.Query(ctx, `SELECT version, name FROM schema_migrations`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int
		var name string
		if scanErr := rows.Scan(&v, &name); scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		applied[v] = name
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	for _, m := range migrations {
		if existing, ok := applied[m.Version]; ok {
			if existing != m.Name {
				return fmt.Errorf("迁移版本 %d 校验冲突: 期望 %s, 实际 %s", m.Version, m.Name, existing)
			}
			continue
		}
		if err := d.WithTx(ctx, func(tx *Tx) error {
			for _, stmt := range m.Statements {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return fmt.Errorf("migration v%d failed: %w", m.Version, err)
				}
			}
			_, err := tx.Exec(ctx, `INSERT INTO schema_migrations(version, name, applied_at) VALUES(?, ?, ?)`, m.Version, m.Name, time.Now().UTC())
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}
