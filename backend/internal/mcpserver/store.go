package mcpserver

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

var (
	ErrTokenNotFound = errors.New("访问密钥不存在或已吊销")
	ErrTokenExpired  = errors.New("访问密钥已过期")
	ErrNonceReused   = errors.New("登录票据已被使用")
)

type TokenRecord struct {
	ID                     string     `json:"id"`
	UserID                 string     `json:"userId"`
	Name                   string     `json:"name"`
	TokenPrefix            string     `json:"tokenPrefix"`
	Kind                   string     `json:"kind"` // api_key | oauth
	ClientName             string     `json:"clientName,omitempty"`
	DailyLimitMicrocredits int64      `json:"dailyLimitMicrocredits"`
	DailyLimitCredits      string     `json:"dailyLimitCredits"`
	TodaySpentMicrocredits int64      `json:"todaySpentMicrocredits"`
	TodaySpentCredits      string     `json:"todaySpentCredits"`
	RPMLimit               int        `json:"rpmLimit"`
	RevokedAt              *time.Time `json:"revokedAt,omitempty"`
	ExpiresAt              *time.Time `json:"expiresAt,omitempty"`
	LastUsedAt             *time.Time `json:"lastUsedAt,omitempty"`
	CreatedAt              time.Time  `json:"createdAt"`
}

type UsageLogRecord struct {
	ID                 string    `json:"id"`
	TokenID            string    `json:"tokenId"`
	UserID             string    `json:"userId"`
	ToolName           string    `json:"toolName"`
	TaskID             string    `json:"taskId,omitempty"`
	Model              string    `json:"model,omitempty"`
	ChargeMicrocredits int64     `json:"chargeMicrocredits"`
	ChargeCredits      string    `json:"chargeCredits"`
	Status             string    `json:"status"`
	ErrorText          string    `json:"errorText,omitempty"`
	CreatedAt          time.Time `json:"createdAt"`
}

type OAuthClientRecord struct {
	ClientID     string
	ClientName   string
	RedirectURIs []string
	CreatedAt    time.Time
}

type OAuthCodeRecord struct {
	ClientID               string
	UserID                 string
	RedirectURI            string
	CodeChallenge          string
	Scope                  string
	DailyLimitMicrocredits int64
	RPMLimit               int
	ExpiresAt              time.Time
}

type Store struct {
	db *sql.DB
	mu sync.Mutex
}

func OpenStore(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, fmt.Errorf("create mcp data dir: %w", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000; PRAGMA foreign_keys=ON;`); err != nil {
		_ = db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS mcp_tokens (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	name TEXT NOT NULL,
	token_prefix TEXT NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	kind TEXT NOT NULL DEFAULT 'api_key',
	client_name TEXT NOT NULL DEFAULT '',
	daily_limit_microcredits INTEGER NOT NULL DEFAULT 0,
	rpm_limit INTEGER NOT NULL DEFAULT 10,
	revoked_at INTEGER,
	expires_at INTEGER,
	last_used_at INTEGER,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mcp_tokens_user ON mcp_tokens(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS mcp_usage_logs (
	id TEXT PRIMARY KEY,
	token_id TEXT NOT NULL,
	user_id TEXT NOT NULL,
	tool_name TEXT NOT NULL,
	task_id TEXT NOT NULL DEFAULT '',
	model TEXT NOT NULL DEFAULT '',
	charge_microcredits INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL,
	error_text TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mcp_usage_token_time ON mcp_usage_logs(token_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_mcp_usage_user_time ON mcp_usage_logs(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS mcp_oauth_clients (
	client_id TEXT PRIMARY KEY,
	client_name TEXT NOT NULL,
	redirect_uris_json TEXT NOT NULL,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS mcp_oauth_codes (
	code_hash TEXT PRIMARY KEY,
	client_id TEXT NOT NULL,
	user_id TEXT NOT NULL,
	redirect_uri TEXT NOT NULL,
	code_challenge TEXT NOT NULL,
	scope TEXT NOT NULL DEFAULT 'mcp',
	daily_limit_microcredits INTEGER NOT NULL DEFAULT 0,
	rpm_limit INTEGER NOT NULL DEFAULT 10,
	expires_at INTEGER NOT NULL,
	used_at INTEGER
);

CREATE TABLE IF NOT EXISTS mcp_used_nonces (
	nonce TEXT PRIMARY KEY,
	expires_at INTEGER NOT NULL
);
`
	_, err := s.db.Exec(schema)
	return err
}

func (s *Store) ConsumeNonce(nonce string, expiresAt time.Time, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.db.Exec(`DELETE FROM mcp_used_nonces WHERE expires_at < ?`, now.UTC().Unix())
	res, err := s.db.Exec(`INSERT OR IGNORE INTO mcp_used_nonces(nonce, expires_at) VALUES(?, ?)`, nonce, expiresAt.UTC().Unix())
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNonceReused
	}
	return nil
}

func (s *Store) CreateToken(userID, name, kind, clientName string, dailyLimitMicrocredits int64, rpmLimit int, expiresAt *time.Time) (string, TokenRecord, error) {
	if rpmLimit <= 0 {
		rpmLimit = 10
	}
	if dailyLimitMicrocredits < 0 {
		dailyLimitMicrocredits = 0
	}
	rawSecret, err := randomURLToken(32)
	if err != nil {
		return "", TokenRecord{}, err
	}
	prefixTag := "hb_mcp_"
	if kind == "oauth" {
		prefixTag = "hb_oauth_"
	}
	plaintext := prefixTag + rawSecret
	tokenPrefix := plaintext
	if len(tokenPrefix) > 16 {
		tokenPrefix = tokenPrefix[:16] + "..."
	}
	tokenHash := sha256Hex(plaintext)
	id, err := randomHex(16)
	if err != nil {
		return "", TokenRecord{}, err
	}
	now := time.Now().UTC()
	var expUnix sql.NullInt64
	if expiresAt != nil {
		expUnix = sql.NullInt64{Int64: expiresAt.UTC().Unix(), Valid: true}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.Exec(
		`INSERT INTO mcp_tokens(id, user_id, name, token_prefix, token_hash, kind, client_name, daily_limit_microcredits, rpm_limit, expires_at, created_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, strings.TrimSpace(name), tokenPrefix, tokenHash, kind, strings.TrimSpace(clientName), dailyLimitMicrocredits, rpmLimit, expUnix, now.Unix(),
	)
	if err != nil {
		return "", TokenRecord{}, err
	}
	rec := TokenRecord{
		ID:                     id,
		UserID:                 userID,
		Name:                   strings.TrimSpace(name),
		TokenPrefix:            tokenPrefix,
		Kind:                   kind,
		ClientName:             strings.TrimSpace(clientName),
		DailyLimitMicrocredits: dailyLimitMicrocredits,
		DailyLimitCredits:      FormatCredits(dailyLimitMicrocredits),
		TodaySpentCredits:      "0",
		RPMLimit:               rpmLimit,
		ExpiresAt:              expiresAt,
		CreatedAt:              now,
	}
	return plaintext, rec, nil
}

func (s *Store) AuthenticateToken(plaintext string, now time.Time) (*TokenRecord, error) {
	plaintext = strings.TrimSpace(plaintext)
	if plaintext == "" {
		return nil, ErrTokenNotFound
	}
	tokenHash := sha256Hex(plaintext)
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.db.QueryRow(
		`SELECT id, user_id, name, token_prefix, kind, client_name, daily_limit_microcredits, rpm_limit, revoked_at, expires_at, last_used_at, created_at
		 FROM mcp_tokens WHERE token_hash = ?`,
		tokenHash,
	)
	rec, err := scanTokenRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrTokenNotFound
		}
		return nil, err
	}
	if rec.RevokedAt != nil {
		return nil, ErrTokenNotFound
	}
	if rec.ExpiresAt != nil && now.UTC().After(*rec.ExpiresAt) {
		return nil, ErrTokenExpired
	}
	_, _ = s.db.Exec(`UPDATE mcp_tokens SET last_used_at = ? WHERE id = ?`, now.UTC().Unix(), rec.ID)
	rec.TodaySpentMicrocredits = s.tokenSpentSinceLocked(rec.ID, beijingDayStartUnix(now))
	rec.TodaySpentCredits = FormatCredits(rec.TodaySpentMicrocredits)
	return &rec, nil
}

func (s *Store) TodaySpentForToken(tokenID string, now time.Time) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tokenSpentSinceLocked(tokenID, beijingDayStartUnix(now))
}

func (s *Store) ListTokensForUser(userID string, now time.Time) ([]TokenRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(
		`SELECT id, user_id, name, token_prefix, kind, client_name, daily_limit_microcredits, rpm_limit, revoked_at, expires_at, last_used_at, created_at
		 FROM mcp_tokens WHERE user_id = ? ORDER BY created_at DESC LIMIT 100`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	result := make([]TokenRecord, 0, 16)
	for rows.Next() {
		rec, err := scanTokenRows(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		result = append(result, rec)
	}
	rowsErr := rows.Err()
	_ = rows.Close()
	if rowsErr != nil {
		return nil, rowsErr
	}
	// Close rows before running secondary queries on the single-connection SQLite pool.
	dayStart := beijingDayStartUnix(now)
	for i := range result {
		result[i].TodaySpentMicrocredits = s.tokenSpentSinceLocked(result[i].ID, dayStart)
		result[i].TodaySpentCredits = FormatCredits(result[i].TodaySpentMicrocredits)
	}
	return result, nil
}

func (s *Store) UpdateTokenLimits(userID, tokenID string, dailyLimitMicrocredits int64, rpmLimit int) error {
	if dailyLimitMicrocredits < 0 {
		dailyLimitMicrocredits = 0
	}
	if rpmLimit <= 0 {
		rpmLimit = 10
	}
	_, err := s.UpdateToken(userID, tokenID, nil, &dailyLimitMicrocredits, &rpmLimit, time.Now().UTC())
	return err
}

func (s *Store) UpdateToken(userID, tokenID string, name *string, dailyLimitMicrocredits *int64, rpmLimit *int, now time.Time) (*TokenRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.db.QueryRow(
		`SELECT id, user_id, name, token_prefix, kind, client_name, daily_limit_microcredits, rpm_limit, revoked_at, expires_at, last_used_at, created_at
		 FROM mcp_tokens WHERE id = ? AND user_id = ? AND revoked_at IS NULL`,
		tokenID, userID,
	)
	rec, err := scanTokenRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrTokenNotFound
		}
		return nil, err
	}
	nextName := rec.Name
	if name != nil {
		trimmed := truncateText(*name, 60)
		if trimmed == "" {
			return nil, errors.New("密钥名称不能为空")
		}
		nextName = trimmed
	}
	nextDaily := rec.DailyLimitMicrocredits
	if dailyLimitMicrocredits != nil {
		nextDaily = *dailyLimitMicrocredits
		if nextDaily < 0 {
			nextDaily = 0
		}
	}
	nextRPM := rec.RPMLimit
	if rpmLimit != nil {
		nextRPM = *rpmLimit
		if nextRPM < 1 {
			nextRPM = 1
		}
		if nextRPM > 120 {
			nextRPM = 120
		}
	}
	res, err := s.db.Exec(
		`UPDATE mcp_tokens SET name = ?, daily_limit_microcredits = ?, rpm_limit = ? WHERE id = ? AND user_id = ? AND revoked_at IS NULL`,
		nextName, nextDaily, nextRPM, tokenID, userID,
	)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrTokenNotFound
	}
	rec.Name = nextName
	rec.DailyLimitMicrocredits = nextDaily
	rec.DailyLimitCredits = FormatCredits(nextDaily)
	rec.RPMLimit = nextRPM
	rec.TodaySpentMicrocredits = s.tokenSpentSinceLocked(rec.ID, beijingDayStartUnix(now))
	rec.TodaySpentCredits = FormatCredits(rec.TodaySpentMicrocredits)
	return &rec, nil
}

func (s *Store) RevokeToken(userID, tokenID string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`UPDATE mcp_tokens SET revoked_at = ? WHERE id = ? AND user_id = ? AND revoked_at IS NULL`,
		now.UTC().Unix(), tokenID, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTokenNotFound
	}
	return nil
}

func (s *Store) RecordUsage(entry UsageLogRecord) error {
	if entry.ID == "" {
		id, err := randomHex(12)
		if err != nil {
			return err
		}
		entry.ID = id
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`INSERT INTO mcp_usage_logs(id, token_id, user_id, tool_name, task_id, model, charge_microcredits, status, error_text, created_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.ID, entry.TokenID, entry.UserID, entry.ToolName, entry.TaskID, entry.Model, entry.ChargeMicrocredits, entry.Status, truncateText(entry.ErrorText, 500), entry.CreatedAt.Unix(),
	)
	return err
}

func (s *Store) ListUsageForUser(userID string, limit int) ([]UsageLogRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(
		`SELECT id, token_id, user_id, tool_name, task_id, model, charge_microcredits, status, error_text, created_at
		 FROM mcp_usage_logs WHERE user_id = ? ORDER BY created_at DESC LIMIT ?`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UsageLogRecord, 0, limit)
	for rows.Next() {
		var rec UsageLogRecord
		var createdUnix int64
		if err := rows.Scan(&rec.ID, &rec.TokenID, &rec.UserID, &rec.ToolName, &rec.TaskID, &rec.Model, &rec.ChargeMicrocredits, &rec.Status, &rec.ErrorText, &createdUnix); err != nil {
			return nil, err
		}
		rec.CreatedAt = time.Unix(createdUnix, 0).UTC()
		rec.ChargeCredits = FormatCredits(rec.ChargeMicrocredits)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) TodaySpentForUser(userID string, now time.Time) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var total sql.NullInt64
	_ = s.db.QueryRow(
		`SELECT COALESCE(SUM(charge_microcredits), 0) FROM mcp_usage_logs WHERE user_id = ? AND status = 'ok' AND created_at >= ?`,
		userID, beijingDayStartUnix(now),
	).Scan(&total)
	return total.Int64
}

func (s *Store) tokenSpentSinceLocked(tokenID string, sinceUnix int64) int64 {
	var total sql.NullInt64
	_ = s.db.QueryRow(
		`SELECT COALESCE(SUM(charge_microcredits), 0) FROM mcp_usage_logs WHERE token_id = ? AND status = 'ok' AND created_at >= ?`,
		tokenID, sinceUnix,
	).Scan(&total)
	return total.Int64
}

func (s *Store) RegisterOAuthClient(clientName string, redirectURIs []string) (OAuthClientRecord, error) {
	idSuffix, err := randomHex(16)
	if err != nil {
		return OAuthClientRecord{}, err
	}
	clientID := "hb_" + idSuffix
	rawURIs, err := json.Marshal(redirectURIs)
	if err != nil {
		return OAuthClientRecord{}, err
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.Exec(
		`INSERT INTO mcp_oauth_clients(client_id, client_name, redirect_uris_json, created_at) VALUES(?, ?, ?, ?)`,
		clientID, strings.TrimSpace(clientName), string(rawURIs), now.Unix(),
	)
	if err != nil {
		return OAuthClientRecord{}, err
	}
	return OAuthClientRecord{
		ClientID:     clientID,
		ClientName:   strings.TrimSpace(clientName),
		RedirectURIs: redirectURIs,
		CreatedAt:    now,
	}, nil
}

func (s *Store) GetOAuthClient(clientID string) (*OAuthClientRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var name, rawURIs string
	var createdUnix int64
	err := s.db.QueryRow(
		`SELECT client_name, redirect_uris_json, created_at FROM mcp_oauth_clients WHERE client_id = ?`,
		strings.TrimSpace(clientID),
	).Scan(&name, &rawURIs, &createdUnix)
	if err != nil {
		return nil, err
	}
	var uris []string
	if err := json.Unmarshal([]byte(rawURIs), &uris); err != nil {
		return nil, err
	}
	return &OAuthClientRecord{
		ClientID:     strings.TrimSpace(clientID),
		ClientName:   name,
		RedirectURIs: uris,
		CreatedAt:    time.Unix(createdUnix, 0).UTC(),
	}, nil
}

func (s *Store) CreateOAuthCode(rec OAuthCodeRecord) (string, error) {
	code, err := randomURLToken(32)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.Exec(
		`INSERT INTO mcp_oauth_codes(code_hash, client_id, user_id, redirect_uri, code_challenge, scope, daily_limit_microcredits, rpm_limit, expires_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sha256Hex(code), rec.ClientID, rec.UserID, rec.RedirectURI, rec.CodeChallenge, rec.Scope, rec.DailyLimitMicrocredits, rec.RPMLimit, rec.ExpiresAt.UTC().Unix(),
	)
	if err != nil {
		return "", err
	}
	return code, nil
}

func (s *Store) ConsumeOAuthCode(code string, now time.Time) (*OAuthCodeRecord, error) {
	hash := sha256Hex(strings.TrimSpace(code))
	s.mu.Lock()
	defer s.mu.Unlock()
	var rec OAuthCodeRecord
	var expUnix int64
	var usedAt sql.NullInt64
	err := s.db.QueryRow(
		`SELECT client_id, user_id, redirect_uri, code_challenge, scope, daily_limit_microcredits, rpm_limit, expires_at, used_at
		 FROM mcp_oauth_codes WHERE code_hash = ?`,
		hash,
	).Scan(&rec.ClientID, &rec.UserID, &rec.RedirectURI, &rec.CodeChallenge, &rec.Scope, &rec.DailyLimitMicrocredits, &rec.RPMLimit, &expUnix, &usedAt)
	if err != nil {
		return nil, errors.New("授权码无效或不存在")
	}
	if usedAt.Valid {
		return nil, errors.New("授权码已被使用")
	}
	rec.ExpiresAt = time.Unix(expUnix, 0).UTC()
	if now.UTC().After(rec.ExpiresAt) {
		return nil, errors.New("授权码已过期")
	}
	_, err = s.db.Exec(`UPDATE mcp_oauth_codes SET used_at = ? WHERE code_hash = ?`, now.UTC().Unix(), hash)
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTokenRow(row *sql.Row) (TokenRecord, error) {
	return scanTokenGeneric(row)
}

func scanTokenRows(rows *sql.Rows) (TokenRecord, error) {
	return scanTokenGeneric(rows)
}

func scanTokenGeneric(sc rowScanner) (TokenRecord, error) {
	var rec TokenRecord
	var revokedAt, expiresAt, lastUsedAt sql.NullInt64
	var createdUnix int64
	if err := sc.Scan(&rec.ID, &rec.UserID, &rec.Name, &rec.TokenPrefix, &rec.Kind, &rec.ClientName, &rec.DailyLimitMicrocredits, &rec.RPMLimit, &revokedAt, &expiresAt, &lastUsedAt, &createdUnix); err != nil {
		return TokenRecord{}, err
	}
	rec.CreatedAt = time.Unix(createdUnix, 0).UTC()
	rec.DailyLimitCredits = FormatCredits(rec.DailyLimitMicrocredits)
	if revokedAt.Valid {
		t := time.Unix(revokedAt.Int64, 0).UTC()
		rec.RevokedAt = &t
	}
	if expiresAt.Valid {
		t := time.Unix(expiresAt.Int64, 0).UTC()
		rec.ExpiresAt = &t
	}
	if lastUsedAt.Valid {
		t := time.Unix(lastUsedAt.Int64, 0).UTC()
		rec.LastUsedAt = &t
	}
	return rec, nil
}

func beijingDayStartUnix(now time.Time) int64 {
	loc := time.FixedZone("Asia/Shanghai", 8*3600)
	local := now.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	return start.UTC().Unix()
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func randomURLToken(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func truncateText(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen])
}
