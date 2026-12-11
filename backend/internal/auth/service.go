package auth

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"time"

	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/configcenter"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/database"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/kernel"
	"golang.org/x/crypto/bcrypt"
)

const (
	RoleAdmin      = "admin"
	RoleUser       = "user"
	StatusActive   = "active"
	StatusDisabled = "disabled"
	SessionCookie  = "huabutv_session"
)

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)

type User struct {
	ID              string     `json:"id"`
	Username        string     `json:"username"`
	Email           string     `json:"email,omitempty"`
	DisplayName     string     `json:"displayName"`
	Role            string     `json:"role"`
	Status          string     `json:"status"`
	AvatarURL       string     `json:"avatarUrl,omitempty"`
	LastCheckinDate string     `json:"lastCheckinDate,omitempty"`
	LastLoginAt     *time.Time `json:"lastLoginAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type Service struct {
	db       *database.DB
	config   *configcenter.Center
	limiter  *RateLimiter
	onSignup func(ctx context.Context, userID string, bonusMicrocredits int64)
}

func NewService(db *database.DB, config *configcenter.Center, limiter *RateLimiter) *Service {
	return &Service{db: db, config: config, limiter: limiter}
}

func (s *Service) SetSignupHook(fn func(ctx context.Context, userID string, bonusMicrocredits int64)) {
	s.onSignup = fn
}

func (s *Service) EnsureBootstrapAdmin(ctx context.Context, username, password string) error {
	username = strings.TrimSpace(username)
	password = strings.TrimSpace(password)
	if username == "" || password == "" {
		return nil
	}
	var count int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role = ?`, RoleAdmin).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, _, err := s.createUser(ctx, username, "", username, password, RoleAdmin)
	return err
}

func (s *Service) Register(ctx context.Context, username, email, displayName, password, ip string) (*User, string, error) {
	if !s.limiter.Allow(ctx, "reg-ip:"+ip, 10, 10*time.Minute) {
		return nil, "", kernel.TooManyRequests("注册请求过于频繁，请稍后再试")
	}
	snap, err := s.config.Snapshot(ctx)
	if err != nil {
		return nil, "", kernel.Internal("读取注册配置失败", err)
	}
	var userCount int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		return nil, "", kernel.Internal("查询用户数失败", err)
	}
	if userCount > 0 && !snap.Auth.RegistrationEnabled {
		return nil, "", kernel.Forbidden("registration_disabled", "当前站点暂未开放公开注册")
	}
	username = strings.TrimSpace(username)
	if !usernameRe.MatchString(username) {
		return nil, "", kernel.BadRequest("invalid_username", "用户名需为 3-32 位字母、数字、点、下划线或短横线")
	}
	if len(password) < snap.Auth.PasswordMinLength {
		return nil, "", kernel.BadRequest("weak_password", "密码长度不能少于配置要求")
	}
	role := RoleUser
	if userCount == 0 {
		role = RoleAdmin
	}
	user, bonus, err := s.createUser(ctx, username, strings.TrimSpace(email), strings.TrimSpace(displayName), password, role)
	if err != nil {
		return nil, "", err
	}
	if s.onSignup != nil && bonus > 0 {
		s.onSignup(ctx, user.ID, bonus)
	}
	token, err := s.CreateSession(ctx, user.ID, ip, "")
	if err != nil {
		return nil, "", err
	}
	return user, token, nil
}

func (s *Service) createUser(ctx context.Context, username, email, displayName, password, role string) (*User, int64, error) {
	var existing string
	err := s.db.QueryRow(ctx, `SELECT id FROM users WHERE LOWER(username) = LOWER(?)`, username).Scan(&existing)
	if err == nil {
		return nil, 0, kernel.Conflict("username_taken", "该用户名已被注册")
	}
	if err != sql.ErrNoRows {
		return nil, 0, kernel.Internal("检查用户名失败", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, 0, kernel.Internal("密码加密失败", err)
	}
	if displayName == "" {
		displayName = username
	}
	now := time.Now().UTC()
	user := &User{
		ID:          kernel.NewID("usr"),
		Username:    username,
		Email:       email,
		DisplayName: displayName,
		Role:        role,
		Status:      StatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	snap, _ := s.config.Snapshot(ctx)
	var bonus int64
	if snap.Billing.CreditsEnabled && snap.Billing.SignupBonusMicrocredits > 0 {
		bonus = snap.Billing.SignupBonusMicrocredits
	}
	err = s.db.WithTx(ctx, func(tx *database.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users(id, username, email, display_name, password_hash, role, status, avatar_url, last_checkin_date, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, '', '', ?, ?)
		`, user.ID, user.Username, user.Email, user.DisplayName, string(hash), user.Role, user.Status, now, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO credit_accounts(user_id, balance_microcredits, frozen_microcredits, updated_at)
			VALUES(?, 0, 0, ?)
		`, user.ID, now)
		return err
	})
	if err != nil {
		return nil, 0, kernel.Internal("创建账号失败", err)
	}
	return user, bonus, nil
}

// Login enforces independent IP AND per-account rate limits (preventing X-Forwarded-For bypass).
func (s *Service) Login(ctx context.Context, username, password, ip, userAgent string) (*User, string, error) {
	subject := strings.ToLower(strings.TrimSpace(username))
	if subject == "" || password == "" {
		return nil, "", kernel.BadRequest("missing_credentials", "请输入用户名和密码")
	}
	if !s.limiter.Allow(ctx, "login-ip:"+ip, 20, 5*time.Minute) {
		return nil, "", kernel.TooManyRequests("当前网络登录尝试过于频繁，请 5 分钟后再试")
	}
	if !s.limiter.Allow(ctx, "login-account:"+subject, 10, 5*time.Minute) {
		return nil, "", kernel.TooManyRequests("该账号登录尝试过多，请 5 分钟后再试")
	}

	var user User
	var hash string
	var lastLogin sql.NullTime
	err := s.db.QueryRow(ctx, `
		SELECT id, username, email, display_name, password_hash, role, status, avatar_url, last_checkin_date, last_login_at, created_at, updated_at
		FROM users WHERE LOWER(username) = ? OR (email <> '' AND LOWER(email) = ?)
		LIMIT 1
	`, subject, subject).Scan(
		&user.ID, &user.Username, &user.Email, &user.DisplayName, &hash,
		&user.Role, &user.Status, &user.AvatarURL, &user.LastCheckinDate,
		&lastLogin, &user.CreatedAt, &user.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, "", kernel.Unauthorized("用户名或密码错误")
	}
	if err != nil {
		return nil, "", kernel.Internal("查询账号失败", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return nil, "", kernel.Unauthorized("用户名或密码错误")
	}
	if user.Status != StatusActive {
		return nil, "", kernel.Forbidden("account_disabled", "该账号已被停用，请联系管理员")
	}
	now := time.Now().UTC()
	user.LastLoginAt = &now
	_, _ = s.db.Exec(ctx, `UPDATE users SET last_login_at = ?, updated_at = ? WHERE id = ?`, now, now, user.ID)

	token, err := s.CreateSession(ctx, user.ID, ip, userAgent)
	if err != nil {
		return nil, "", err
	}
	return &user, token, nil
}

func (s *Service) CreateSession(ctx context.Context, userID, ip, userAgent string) (string, error) {
	snap, _ := s.config.Snapshot(ctx)
	ttl := time.Duration(snap.Auth.SessionTTLHours) * time.Hour
	if ttl < time.Hour {
		ttl = 7 * 24 * time.Hour
	}
	token := kernel.RandomToken(32)
	hash := kernel.HashToken(token)
	now := time.Now().UTC()
	_, err := s.db.Exec(ctx, `
		INSERT INTO sessions(token_hash, user_id, ip, user_agent, expires_at, created_at)
		VALUES(?, ?, ?, ?, ?, ?)
	`, hash, userID, ip, userAgent, now.Add(ttl), now)
	if err != nil {
		return "", kernel.Internal("创建会话失败", err)
	}
	return token, nil
}

func (s *Service) AuthenticateToken(ctx context.Context, token string) (*User, error) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return nil, kernel.Unauthorized("请先登录")
	}
	hash := kernel.HashToken(trimmed)
	var user User
	var lastLogin sql.NullTime
	var expiresAt time.Time
	err := s.db.QueryRow(ctx, `
		SELECT u.id, u.username, u.email, u.display_name, u.role, u.status, u.avatar_url, u.last_checkin_date, u.last_login_at, u.created_at, u.updated_at, s.expires_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?
	`, hash).Scan(
		&user.ID, &user.Username, &user.Email, &user.DisplayName, &user.Role,
		&user.Status, &user.AvatarURL, &user.LastCheckinDate, &lastLogin,
		&user.CreatedAt, &user.UpdatedAt, &expiresAt,
	)
	if err == sql.ErrNoRows {
		return nil, kernel.Unauthorized("登录已过期，请重新登录")
	}
	if err != nil {
		return nil, kernel.Internal("验证会话失败", err)
	}
	if time.Now().UTC().After(expiresAt) {
		_, _ = s.db.Exec(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash)
		return nil, kernel.Unauthorized("登录已过期，请重新登录")
	}
	if user.Status != StatusActive {
		return nil, kernel.Forbidden("account_disabled", "该账号已被停用")
	}
	if lastLogin.Valid {
		t := lastLogin.Time
		user.LastLoginAt = &t
	}
	return &user, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	_, err := s.db.Exec(ctx, `DELETE FROM sessions WHERE token_hash = ?`, kernel.HashToken(strings.TrimSpace(token)))
	return err
}

func (s *Service) GetUserByID(ctx context.Context, userID string) (*User, error) {
	var user User
	var lastLogin sql.NullTime
	err := s.db.QueryRow(ctx, `
		SELECT id, username, email, display_name, role, status, avatar_url, last_checkin_date, last_login_at, created_at, updated_at
		FROM users WHERE id = ?
	`, userID).Scan(
		&user.ID, &user.Username, &user.Email, &user.DisplayName, &user.Role,
		&user.Status, &user.AvatarURL, &user.LastCheckinDate, &lastLogin,
		&user.CreatedAt, &user.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, kernel.NotFound("user_not_found", "用户不存在")
	}
	if err != nil {
		return nil, kernel.Internal("查询用户失败", err)
	}
	if lastLogin.Valid {
		t := lastLogin.Time
		user.LastLoginAt = &t
	}
	return &user, nil
}

func (s *Service) ListUsers(ctx context.Context, query string, limit, offset int) ([]User, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	like := "%" + strings.ToLower(strings.TrimSpace(query)) + "%"
	var total int
	if err := s.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM users WHERE LOWER(username) LIKE ? OR LOWER(display_name) LIKE ? OR LOWER(email) LIKE ?
	`, like, like, like).Scan(&total); err != nil {
		return nil, 0, kernel.Internal("统计用户失败", err)
	}
	rows, err := s.db.Query(ctx, `
		SELECT id, username, email, display_name, role, status, avatar_url, last_checkin_date, last_login_at, created_at, updated_at
		FROM users
		WHERE LOWER(username) LIKE ? OR LOWER(display_name) LIKE ? OR LOWER(email) LIKE ?
		ORDER BY created_at DESC LIMIT ? OFFSET ?
	`, like, like, like, limit, offset)
	if err != nil {
		return nil, 0, kernel.Internal("查询用户列表失败", err)
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var u User
		var lastLogin sql.NullTime
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.Role, &u.Status, &u.AvatarURL, &u.LastCheckinDate, &lastLogin, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, 0, kernel.Internal("读取用户失败", err)
		}
		if lastLogin.Valid {
			t := lastLogin.Time
			u.LastLoginAt = &t
		}
		users = append(users, u)
	}
	return users, total, nil
}

func (s *Service) UpdateUserRoleStatus(ctx context.Context, actorID, targetUserID, role, status string) (*User, error) {
	if role != "" && role != RoleAdmin && role != RoleUser {
		return nil, kernel.BadRequest("invalid_role", "角色仅支持 admin 或 user")
	}
	if status != "" && status != StatusActive && status != StatusDisabled {
		return nil, kernel.BadRequest("invalid_status", "状态仅支持 active 或 disabled")
	}
	if actorID == targetUserID && status == StatusDisabled {
		return nil, kernel.BadRequest("cannot_disable_self", "不能停用当前登录的管理员账号")
	}
	cur, err := s.GetUserByID(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	if role != "" {
		cur.Role = role
	}
	if status != "" {
		cur.Status = status
	}
	now := time.Now().UTC()
	if _, err := s.db.Exec(ctx, `UPDATE users SET role = ?, status = ?, updated_at = ? WHERE id = ?`, cur.Role, cur.Status, now, cur.ID); err != nil {
		return nil, kernel.Internal("更新用户失败", err)
	}
	if cur.Status == StatusDisabled {
		_, _ = s.db.Exec(ctx, `DELETE FROM sessions WHERE user_id = ?`, cur.ID)
	}
	cur.UpdatedAt = now
	return cur, nil
}

func (s *Service) UpdateProfile(ctx context.Context, userID, displayName, email string) (*User, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" || len(displayName) > 64 {
		return nil, kernel.BadRequest("invalid_display_name", "昵称长度需在 1-64 个字符之间")
	}
	now := time.Now().UTC()
	if _, err := s.db.Exec(ctx, `UPDATE users SET display_name = ?, email = ?, updated_at = ? WHERE id = ?`, displayName, strings.TrimSpace(email), now, userID); err != nil {
		return nil, kernel.Internal("更新资料失败", err)
	}
	return s.GetUserByID(ctx, userID)
}

func (s *Service) AppendAudit(ctx context.Context, actorID, action, targetType, targetID, summary, ip string) {
	_, _ = s.db.Exec(ctx, `
		INSERT INTO audit_logs(id, actor_id, action, target_type, target_id, summary, ip, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)
	`, kernel.NewID("aud"), actorID, action, targetType, targetID, summary, ip, time.Now().UTC())
}

func (s *Service) CleanupExpiredSessions(ctx context.Context) {
	_, _ = s.db.Exec(ctx, `DELETE FROM sessions WHERE expires_at < ?`, time.Now().UTC())
}
