package canvas

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/database"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/kernel"
)

type Project struct {
	ID           string          `json:"id"`
	UserID       string          `json:"userId"`
	Title        string          `json:"title"`
	Description  string          `json:"description"`
	Revision     int64           `json:"revision"`
	Snapshot     json.RawMessage `json:"snapshot,omitempty"`
	ThumbnailURL string          `json:"thumbnailUrl,omitempty"`
	CreatedAt    time.Time       `json:"createdAt"`
	UpdatedAt    time.Time       `json:"updatedAt"`
}

type Service struct {
	db *database.DB
}

func NewService(db *database.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List(ctx context.Context, userID string, limit, offset int) ([]Project, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM canvas_projects WHERE user_id = ?`, userID).Scan(&total); err != nil {
		return nil, 0, kernel.Internal("统计画布失败", err)
	}
	rows, err := s.db.Query(ctx, `
		SELECT id, user_id, title, description, revision, thumbnail_url, created_at, updated_at
		FROM canvas_projects WHERE user_id = ? ORDER BY updated_at DESC LIMIT ? OFFSET ?
	`, userID, limit, offset)
	if err != nil {
		return nil, 0, kernel.Internal("查询画布列表失败", err)
	}
	defer rows.Close()
	var list []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Description, &p.Revision, &p.ThumbnailURL, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, 0, kernel.Internal("读取画布列表失败", err)
		}
		list = append(list, p)
	}
	return list, total, nil
}

func (s *Service) Create(ctx context.Context, userID, title, description string, snapshot json.RawMessage) (*Project, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "未命名画布"
	}
	if len(title) > 120 {
		title = title[:120]
	}
	if len(snapshot) == 0 {
		snapshot = json.RawMessage(`{"nodes":[],"edges":[]}`)
	}
	now := time.Now().UTC()
	p := &Project{
		ID:          kernel.NewID("cvs"),
		UserID:      userID,
		Title:       title,
		Description: strings.TrimSpace(description),
		Revision:    1,
		Snapshot:    snapshot,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO canvas_projects(id, user_id, title, description, revision, snapshot_json, thumbnail_url, created_at, updated_at)
		VALUES(?, ?, ?, ?, 1, ?, '', ?, ?)
	`, p.ID, p.UserID, p.Title, p.Description, string(p.Snapshot), now, now)
	if err != nil {
		return nil, kernel.Internal("创建画布失败", err)
	}
	return p, nil
}

func (s *Service) Get(ctx context.Context, userID, id string) (*Project, error) {
	var p Project
	var raw string
	err := s.db.QueryRow(ctx, `
		SELECT id, user_id, title, description, revision, snapshot_json, thumbnail_url, created_at, updated_at
		FROM canvas_projects WHERE id = ? AND user_id = ?
	`, id, userID).Scan(&p.ID, &p.UserID, &p.Title, &p.Description, &p.Revision, &raw, &p.ThumbnailURL, &p.CreatedAt, &p.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, kernel.NotFound("canvas_not_found", "画布不存在或无权访问")
	}
	if err != nil {
		return nil, kernel.Internal("读取画布失败", err)
	}
	p.Snapshot = json.RawMessage(raw)
	return &p, nil
}

// Save uses optimistic concurrency on revision so stale tabs never silently overwrite newer edits.
func (s *Service) Save(ctx context.Context, userID, id, title, description string, expectedRevision int64, snapshot json.RawMessage) (*Project, error) {
	cur, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if expectedRevision > 0 && expectedRevision != cur.Revision {
		return nil, kernel.Conflict("revision_conflict", "画布已在其他窗口更新，请刷新最新内容后再保存")
	}
	if trimmed := strings.TrimSpace(title); trimmed != "" {
		cur.Title = trimmed
	}
	if description != "" {
		cur.Description = strings.TrimSpace(description)
	}
	if len(snapshot) > 0 {
		if !json.Valid(snapshot) {
			return nil, kernel.BadRequest("invalid_snapshot", "画布数据不是合法 JSON")
		}
		cur.Snapshot = snapshot
	}
	nextRev := cur.Revision + 1
	now := time.Now().UTC()
	res, err := s.db.Exec(ctx, `
		UPDATE canvas_projects SET title = ?, description = ?, revision = ?, snapshot_json = ?, updated_at = ?
		WHERE id = ? AND user_id = ? AND revision = ?
	`, cur.Title, cur.Description, nextRev, string(cur.Snapshot), now, id, userID, cur.Revision)
	if err != nil {
		return nil, kernel.Internal("保存画布失败", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil, kernel.Conflict("revision_conflict", "画布保存冲突，请重试")
	}
	cur.Revision = nextRev
	cur.UpdatedAt = now
	return cur, nil
}

func (s *Service) Delete(ctx context.Context, userID, id string) error {
	res, err := s.db.Exec(ctx, `DELETE FROM canvas_projects WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return kernel.Internal("删除画布失败", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return kernel.NotFound("canvas_not_found", "画布不存在或无权删除")
	}
	return nil
}
