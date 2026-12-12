package database_test

import (
	"strings"
	"testing"

	"huabutv/backend/internal/database"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/repository"
)

func TestAgentHistoryUpgradeFrom109(t *testing.T) {
	db, err := database.Open(database.Config{Driver: "sqlite", DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	if err := database.MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	var historyVersion int64
	if err := db.Table("schema_migrations").Select("version").Where("name = ?", "cloud_agent_history_archives").Scan(&historyVersion).Error; err != nil || historyVersion == 0 {
		t.Fatalf("history migration not registered: %v", err)
	}
	if err := db.Exec(`DELETE FROM schema_migrations WHERE version >= ?`, historyVersion).Error; err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`DROP TABLE cloud_agent_history_archives`,
		`DROP INDEX idx_cloud_agent_executions_history_compacted`,
		`ALTER TABLE cloud_agent_executions DROP COLUMN history_compacted`,
		`ALTER TABLE cloud_agent_executions DROP COLUMN compacted_at`,
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	status, err := database.ReadSchemaStatus(db)
	if err != nil || status.Ready || status.Current != historyVersion-1 {
		t.Fatalf("expected an upgrade from v%d, got %+v, %v", historyVersion-1, status, err)
	}
	state := `{"text":"` + strings.Repeat("保留正文", 80) + `"}`
	if err := db.Exec(`INSERT INTO cloud_agent_executions (id, user_id, conversation_id, status, checkpoint_version, state_json) VALUES ('old-run', 'owner', 'old-run', 'completed', 2, ?)`, state).Error; err != nil {
		t.Fatal(err)
	}
	message := model.CloudAgentMessageRecord{RunID: "old-run", UserID: "owner", Kind: "message", Sequence: 1, MessageJSON: `{"role":"assistant","content":"旧回复"}`}
	if err := db.Create(&message).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	if !db.Migrator().HasIndex(&model.CloudAgentExecution{}, "HistoryCompacted") || !db.Migrator().HasIndex(&model.CloudAgentHistoryArchive{}, "UserID") {
		t.Fatal("missing history indexes after upgrade")
	}
	var usage model.AgentStorageUsage
	if err := db.Take(&usage, "user_id = ?", "owner").Error; err != nil || usage.StoredBytes != int64(len(state)+len(message.MessageJSON)) {
		t.Fatalf("backfilled usage: %+v, %v", usage, err)
	}
	repo := repository.New(db)
	if freed, err := repo.CompactCloudAgentRun("owner", "old-run"); err != nil || freed == 0 {
		t.Fatalf("archiving old run: %d, %v", freed, err)
	}
	if err := db.Exec(`DELETE FROM schema_migrations WHERE version = ?`, historyVersion).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateSchema(db); err != nil {
		t.Fatalf("upgrading pre-repaired tables: %v", err)
	}
	oldRun, err := repo.CloudAgent("owner", "old-run")
	if err != nil || !oldRun.HistoryCompacted || oldRun.CompactedAt == nil || oldRun.StateJSON != state || len(oldRun.Transcript) != 1 || oldRun.Transcript[0].MessageJSON != message.MessageJSON {
		t.Fatalf("old conversation was not preserved: %v", err)
	}
	newRun := &model.CloudAgentExecution{ID: "new-run", UserID: "owner", Status: "completed", StateJSON: `{}`, CheckpointVersion: 2}
	if err := repo.EnsureCloudAgent(newRun); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.DeleteCloudAgentConversation("owner", newRun.ID); err != nil {
		t.Fatal(err)
	}
	if err := database.RequireSchemaVersion(db); err != nil {
		t.Fatal(err)
	}
}
