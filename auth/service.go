package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	dto "github.com/prometheus/client_model/go"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"student-platform/metrics/logger_kim"
)

func (s *AuthService) QueryAuditLogs(ctx context.Context, limit int) ([]AuditLog, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, action, details, ip_address, user_agent, created_at
		FROM audit_logs ORDER BY created_at DESC LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []AuditLog
	for rows.Next() {
		var l AuditLog
		var userID, details sql.NullString
		if err := rows.Scan(&l.ID, &userID, &l.Action, &details, &l.IPAddress, &l.UserAgent, &l.CreatedAt); err != nil {
			continue
		}
		if userID.Valid {
			l.UserID = &userID.String
		}
		if details.Valid {
			json.Unmarshal([]byte(details.String), &l.Details)
		}
		logs = append(logs, l)
	}
	return logs, nil
}

type AuthService struct {
	db     *sql.DB
	redis  *redis.Client
	config Config
	log    logger_kim.Logger
}

func New(db *sql.DB, rdb *redis.Client, cfg Config, log logger_kim.Logger) *AuthService {
	return &AuthService{db: db, redis: rdb, config: cfg, log: log}
}

func (s *AuthService) Close() {
	s.log.Info("auth service shutting down, logging final account states")
	s.LogAllAccountsSummary(context.Background())
}

type Claims struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Role     Role   `json:"role"`
	GroupID  *int   `json:"group_id,omitempty"`
	jwt.RegisteredClaims
}

func (s *AuthService) Login(ctx context.Context, req LoginRequest) (*LoginResponse, error) {
	start := time.Now()
	defer func() {
		loginDuration.WithLabelValues(req.Username).Observe(time.Since(start).Seconds())
	}()

	s.log.Info("login attempt",
		"username", req.Username,
		"ip", req.IP,
		"user_agent", req.UserAgent,
	)

	user, err := s.getUserByUsername(ctx, req.Username)
	if err != nil {
		s.log.Warn("login failed: user not found", "username", req.Username)
		loginAttempts.WithLabelValues("failure", "unknown").Inc()
		return nil, ErrInvalidCredentials
	}

	if !user.IsActive {
		s.log.Warn("login failed: account inactive", "user_id", user.ID, "username", user.Username)
		loginAttempts.WithLabelValues("failure", string(user.Role)).Inc()
		return nil, ErrAccountLocked
	}

	if user.IsLocked && user.LockedUntil != nil && time.Now().Before(*user.LockedUntil) {
		s.log.Warn("login failed: account locked",
			"user_id", user.ID,
			"username", user.Username,
			"locked_until", user.LockedUntil.Format(time.RFC3339),
		)
		loginAttempts.WithLabelValues("failure", string(user.Role)).Inc()
		return nil, ErrAccountLocked
	}
	if user.IsLocked {
		s.resetFailedAttempts(ctx, user.ID)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		s.incrementFailedAttempts(ctx, user.ID)
		s.log.Warn("login failed: invalid password",
			"user_id", user.ID,
			"username", user.Username,
			"failed_attempts", user.FailedLoginAttempts+1,
		)
		failedLoginTotal.WithLabelValues(user.Username, string(user.Role)).Inc()
		loginAttempts.WithLabelValues("failure", string(user.Role)).Inc()
		return nil, ErrInvalidCredentials
	}

	activeSessions, _ := s.countActiveSessions(ctx, user.ID)
	if activeSessions >= s.config.MaxActiveSessions {
		s.log.Warn("login failed: max sessions exceeded",
			"user_id", user.ID,
			"username", user.Username,
			"active_sessions", activeSessions,
			"max", s.config.MaxActiveSessions,
		)
		loginAttempts.WithLabelValues("failure", string(user.Role)).Inc()
		return nil, ErrMaxSessionsExceeded
	}

	accessToken, refreshToken, err := s.generateTokens(user)
	if err != nil {
		s.log.Error("failed to generate tokens", "error", err, "user_id", user.ID)
		return nil, ErrInternal
	}

	session := &Session{
		UserID:       user.ID,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		UserAgent:    req.UserAgent,
		IPAddress:    req.IP,
		ExpiresAt:    time.Now().Add(s.config.RefreshTokenTTL),
	}

	if err := s.saveSession(ctx, session); err != nil {
		s.log.Error("failed to save session", "error", err, "user_id", user.ID)
		return nil, ErrInternal
	}

	s.updateLastLogin(ctx, user.ID, req.IP)
	s.resetFailedAttempts(ctx, user.ID)

	activeSessionsGauge.WithLabelValues(string(user.Role)).Inc()
	loginAttempts.WithLabelValues("success", string(user.Role)).Inc()

	s.log.Info("login successful",
		"user_id", user.ID,
		"username", user.Username,
		"role", string(user.Role),
		"group_id", user.GroupID,
	)

	s.LogAccountState(ctx, user.ID, "login")

	s.AuditLog(ctx, user.ID, "login", map[string]interface{}{
		"ip":         req.IP,
		"user_agent": req.UserAgent,
		"result":     "success",
	})

	return &LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int(s.config.AccessTokenTTL.Seconds()),
		User:         user.ToDTO(),
	}, nil
}

func (s *AuthService) RefreshToken(ctx context.Context, refreshToken string) (*LoginResponse, error) {
	session, err := s.getSessionByRefreshToken(ctx, refreshToken)
	if err != nil {
		s.log.Warn("refresh failed: invalid refresh token", "error", err)
		refreshFailures.WithLabelValues("invalid_token").Inc()
		return nil, ErrInvalidRefreshToken
	}

	if session.RevokedAt != nil || session.ExpiresAt.Before(time.Now()) {
		s.log.Warn("refresh failed: expired or revoked token",
			"session_id", session.ID,
			"revoked", session.RevokedAt != nil,
			"expired", session.ExpiresAt.Before(time.Now()),
		)
		refreshFailures.WithLabelValues("expired_token").Inc()
		return nil, ErrRefreshTokenExpired
	}

	user, err := s.getUserByID(ctx, session.UserID)
	if err != nil {
		s.log.Error("refresh failed: user not found", "user_id", session.UserID)
		return nil, ErrUserNotFound
	}

	s.revokeSession(ctx, session.ID)

	accessToken, newRefreshToken, err := s.generateTokens(user)
	if err != nil {
		s.log.Error("refresh failed: token generation error", "error", err, "user_id", user.ID)
		return nil, ErrInternal
	}

	newSession := &Session{
		UserID:       user.ID,
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
		UserAgent:    session.UserAgent,
		IPAddress:    session.IPAddress,
		ExpiresAt:    time.Now().Add(s.config.RefreshTokenTTL),
	}
	s.saveSession(ctx, newSession)

	refreshSuccess.WithLabelValues(string(user.Role)).Inc()

	s.log.Info("token refreshed", "user_id", user.ID, "username", user.Username, "role", string(user.Role))

	return &LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
		ExpiresIn:    int(s.config.AccessTokenTTL.Seconds()),
		User:         user.ToDTO(),
	}, nil
}

func (s *AuthService) Logout(ctx context.Context, userID, token string) error {
	claims, err := s.validateToken(token)
	if err != nil {
		s.log.Warn("logout failed: invalid token", "user_id", userID)
		return ErrUnauthorized
	}

	ttl := time.Until(claims.ExpiresAt.Time)
	s.blacklistToken(ctx, token, ttl)
	s.revokeSessionByToken(ctx, token)

	activeSessionsGauge.WithLabelValues(string(claims.Role)).Dec()
	logoutTotal.WithLabelValues(string(claims.Role)).Inc()

	s.log.Info("user logged out", "user_id", userID, "username", claims.Username, "role", string(claims.Role))
	s.LogAccountState(ctx, userID, "logout")
	s.AuditLog(ctx, userID, "logout", nil)

	return nil
}

func (s *AuthService) ChangePassword(ctx context.Context, userID string, req ChangePasswordRequest) error {
	user, err := s.getUserByID(ctx, userID)
	if err != nil {
		s.log.Warn("change password failed: user not found", "user_id", userID)
		return ErrUserNotFound
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.OldPassword)); err != nil {
		s.log.Warn("change password failed: wrong old password", "user_id", userID)
		return ErrInvalidCredentials
	}

	if err := s.validatePasswordPolicy(req.NewPassword); err != nil {
		s.log.Warn("change password failed: weak password", "user_id", userID, "error", err)
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), s.config.BcryptCost)
	if err != nil {
		s.log.Error("change password failed: bcrypt error", "error", err)
		return ErrInternal
	}

	_, err = s.db.ExecContext(ctx, `UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`, string(hash), userID)
	if err != nil {
		s.log.Error("change password failed: db update error", "error", err)
		return ErrInternal
	}

	passwordChanges.WithLabelValues(string(user.Role)).Inc()
	s.log.Info("password changed", "user_id", userID, "username", user.Username)
	s.LogAccountState(ctx, userID, "password_changed")
	s.AuditLog(ctx, userID, "password_change", nil)

	return nil
}

func (s *AuthService) ResetPassword(ctx context.Context, adminID, userID string) (string, error) {
	admin, err := s.getUserByID(ctx, adminID)
	if err != nil {
		s.log.Warn("reset password failed: admin not found", "admin_id", adminID)
		return "", ErrUserNotFound
	}
	if admin.Role != RoleSuperAdmin && admin.Role != RoleAdmin {
		s.log.Warn("reset password failed: forbidden", "admin_id", adminID, "admin_role", string(admin.Role))
		return "", ErrForbidden
	}

	tempPass, err := generateRandomPassword(16)
	if err != nil {
		s.log.Error("reset password failed: generate error", "error", err)
		return "", ErrInternal
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(tempPass), s.config.BcryptCost)
	if err != nil {
		s.log.Error("reset password failed: bcrypt error", "error", err)
		return "", ErrInternal
	}

	_, err = s.db.ExecContext(ctx, `UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`, string(hash), userID)
	if err != nil {
		s.log.Error("reset password failed: db update error", "error", err)
		return "", ErrInternal
	}

	s.log.Info("password reset",
		"admin_id", adminID,
		"admin_username", admin.Username,
		"target_user_id", userID,
	)
	s.LogAccountState(ctx, userID, "password_reset")
	s.AuditLog(ctx, adminID, "password_reset", map[string]interface{}{
		"target_user": userID,
	})

	return tempPass, nil
}

func (s *AuthService) CreateUser(ctx context.Context, req CreateUserRequest, createdBy string) (*UserDTO, error) {
	creator, err := s.getUserByID(ctx, createdBy)
	if err != nil {
		s.log.Warn("create user failed: creator not found", "created_by", createdBy)
		return nil, ErrUserNotFound
	}
	if creator.Role != RoleSuperAdmin && creator.Role != RoleAdmin {
		s.log.Warn("create user failed: forbidden", "created_by", createdBy, "role", string(creator.Role))
		return nil, ErrForbidden
	}

	exists, err := s.checkUserExists(ctx, req.Username, req.Email)
	if err != nil {
		return nil, ErrInternal
	}
	if exists {
		s.log.Warn("create user failed: already exists", "username", req.Username, "email", req.Email)
		return nil, ErrUserAlreadyExists
	}

	password := req.Password
	if password == "" {
		password, err = generateRandomPassword(12)
		if err != nil {
			return nil, ErrInternal
		}
	}

	if err := s.validatePasswordPolicy(password); err != nil {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.config.BcryptCost)
	if err != nil {
		return nil, ErrInternal
	}

	var userID string
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO users (username, email, password_hash, role, group_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, req.Username, req.Email, string(hash), req.Role, req.GroupID).Scan(&userID)
	if err != nil {
		s.log.Error("create user failed: db insert error", "error", err, "username", req.Username)
		return nil, ErrInternal
	}

	totalUsers.Inc()

	user, err := s.getUserByID(ctx, userID)
	if err != nil {
		return nil, ErrInternal
	}

	dto := user.ToDTO()

	s.log.Info("user created",
		"created_by", createdBy,
		"target_user_id", userID,
		"username", req.Username,
		"role", string(req.Role),
		"group_id", req.GroupID,
	)
	s.LogAccountState(ctx, userID, "user_created")
	s.AuditLog(ctx, createdBy, "user_created", map[string]interface{}{
		"target_user": userID,
		"username":    req.Username,
		"role":        string(req.Role),
	})

	return &dto, nil
}

func (s *AuthService) LockUser(ctx context.Context, adminID, userID string, duration time.Duration) error {
	admin, err := s.getUserByID(ctx, adminID)
	if err != nil {
		s.log.Warn("lock user failed: admin not found", "admin_id", adminID)
		return ErrUserNotFound
	}
	if admin.Role != RoleSuperAdmin && admin.Role != RoleAdmin {
		s.log.Warn("lock user failed: forbidden", "admin_id", adminID, "admin_role", string(admin.Role))
		return ErrForbidden
	}

	target, err := s.getUserByID(ctx, userID)
	if err != nil {
		s.log.Warn("lock user failed: target not found", "target_id", userID)
		return ErrUserNotFound
	}

	lockedUntil := time.Now().Add(duration)
	_, err = s.db.ExecContext(ctx, `
		UPDATE users SET is_locked = true, locked_until = $1, updated_at = NOW() WHERE id = $2
	`, lockedUntil, userID)
	if err != nil {
		s.log.Error("lock user failed: db update error", "error", err)
		return ErrInternal
	}

	lockedAccounts.Inc()

	s.log.Warn("ACCOUNT LOCKED",
		"admin_id", adminID,
		"admin_username", admin.Username,
		"target_user_id", userID,
		"target_username", target.Username,
		"target_role", string(target.Role),
		"locked_until", lockedUntil.Format(time.RFC3339),
		"duration", duration.String(),
	)
	s.LogAccountState(ctx, userID, "locked")
	s.AuditLog(ctx, adminID, "user_locked", map[string]interface{}{
		"target_user": userID,
		"locked_until": lockedUntil.Format(time.RFC3339),
	})

	return nil
}

func (s *AuthService) UnlockUser(ctx context.Context, adminID, userID string) error {
	admin, err := s.getUserByID(ctx, adminID)
	if err != nil {
		s.log.Warn("unlock user failed: admin not found", "admin_id", adminID)
		return ErrUserNotFound
	}

	target, err := s.getUserByID(ctx, userID)
	if err != nil {
		s.log.Warn("unlock user failed: target not found", "target_id", userID)
		return ErrUserNotFound
	}

	_, err = s.db.ExecContext(ctx, `
		UPDATE users SET is_locked = false, locked_until = NULL, failed_login_attempts = 0, updated_at = NOW() WHERE id = $1
	`, userID)
	if err != nil {
		s.log.Error("unlock user failed: db update error", "error", err)
		return ErrInternal
	}

	lockedAccounts.Dec()

	s.log.Info("ACCOUNT UNLOCKED",
		"admin_id", adminID,
		"admin_username", admin.Username,
		"target_user_id", userID,
		"target_username", target.Username,
	)
	s.LogAccountState(ctx, userID, "unlocked")
	s.AuditLog(ctx, adminID, "user_unlocked", map[string]interface{}{
		"target_user": userID,
	})

	return nil
}

func (s *AuthService) LogAccountState(ctx context.Context, userID string, event string) {
	user, err := s.getUserByID(ctx, userID)
	if err != nil {
		s.log.Error("failed to log account state", "error", err, "user_id", userID)
		return
	}

	s.log.Info("ACCOUNT STATE",
		"event", event,
		"user_id", user.ID,
		"username", user.Username,
		"email", user.Email,
		"role", string(user.Role),
		"group_id", user.GroupID,
		"is_active", user.IsActive,
		"is_locked", user.IsLocked,
		"failed_attempts", user.FailedLoginAttempts,
		"last_login", func() string {
			if user.LastLoginAt != nil {
				return user.LastLoginAt.Format(time.RFC3339)
			}
			return "never"
		}(),
		"last_login_ip", user.LastLoginIP,
		"locked_until", func() string {
			if user.LockedUntil != nil {
				return user.LockedUntil.Format(time.RFC3339)
			}
			return "n/a"
		}(),
		"created_at", user.CreatedAt.Format(time.RFC3339),
	)
}

func (s *AuthService) LogAllAccountsSummary(ctx context.Context) {
	total := 0
	active := 0
	locked := 0
	byRole := make(map[string]int)

	rows, err := s.db.QueryContext(ctx, `
		SELECT role, is_active, is_locked FROM users WHERE deleted_at IS NULL
	`)
	if err != nil {
		s.log.Error("failed to query accounts summary", "error", err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var role string
		var isActive, isLocked bool
		if err := rows.Scan(&role, &isActive, &isLocked); err != nil {
			continue
		}
		total++
		byRole[role]++
		if isActive {
			active++
		}
		if isLocked {
			locked++
		}
	}

	s.log.Info("ACCOUNTS SUMMARY",
		"total_users", total,
		"active_users", active,
		"locked_users", locked,
		"inactive_users", total-active,
		"by_role", byRole,
	)
}

func (s *AuthService) GetActiveSessions(ctx context.Context, userID string) ([]SessionDTO, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_agent, ip_address, created_at, expires_at, revoked_at
		FROM sessions WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > NOW()
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []SessionDTO
	for rows.Next() {
		var s SessionDTO
		var revokedAt *time.Time
		if err := rows.Scan(&s.ID, &s.UserAgent, &s.IPAddress, &s.CreatedAt, &s.ExpiresAt, &revokedAt); err != nil {
			continue
		}
		s.IsActive = revokedAt == nil
		sessions = append(sessions, s)
	}
	return sessions, nil
}

func (s *AuthService) RevokeSession(ctx context.Context, userID, sessionID string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE sessions SET revoked_at = NOW() WHERE id = $1 AND user_id = $2
	`, sessionID, userID)
	if err != nil {
		return err
	}

	sessionRevocations.WithLabelValues("user").Inc()
	return nil
}

func (s *AuthService) GetUserByID(ctx context.Context, id string) (*User, error) {
	return s.getUserByID(ctx, id)
}

func (s *AuthService) ListUsers(ctx context.Context, role string) ([]UserDTO, error) {
	var rows *sql.Rows
	var err error

	if role != "" {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, username, email, role, group_id, is_active, is_locked, created_at
			FROM users WHERE deleted_at IS NULL AND role = $1 ORDER BY created_at DESC
		`, role)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, username, email, role, group_id, is_active, is_locked, created_at
			FROM users WHERE deleted_at IS NULL ORDER BY created_at DESC
		`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []UserDTO
	for rows.Next() {
		var u UserDTO
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.GroupID, &u.IsActive, &u.IsLocked, &u.CreatedAt); err != nil {
			continue
		}
		users = append(users, u)
	}
	return users, nil
}

func (s *AuthService) GetAuthMetrics() map[string]interface{} {
	return map[string]interface{}{
		"total_users":      getGaugeValue(totalUsers),
		"locked_accounts":  getGaugeValue(lockedAccounts),
		"active_sessions":  getGaugeValues(activeSessionsGauge),
	}
}

func (s *AuthService) GetGroups(ctx context.Context) ([]Group, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, teacher_id, max_students, quota_disk_gb, quota_max_projects, created_at FROM groups ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []Group
	for rows.Next() {
		var g Group
		if err := rows.Scan(&g.ID, &g.Name, &g.TeacherID, &g.MaxStudents, &g.QuotaDiskGB, &g.QuotaMaxProjects, &g.CreatedAt); err != nil {
			continue
		}
		groups = append(groups, g)
	}
	return groups, nil
}

func (s *AuthService) CreateGroup(ctx context.Context, name string, teacherID *string) (*Group, error) {
	var g Group
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO groups (name, teacher_id) VALUES ($1, $2)
		RETURNING id, name, teacher_id, max_students, quota_disk_gb, quota_max_projects, created_at
	`, name, teacherID).Scan(&g.ID, &g.Name, &g.TeacherID, &g.MaxStudents, &g.QuotaDiskGB, &g.QuotaMaxProjects, &g.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &g, nil
}

func (s *AuthService) validatePasswordPolicy(password string) error {
	if len(password) < 8 {
		return ErrWeakPassword
	}
	hasNumber := false
	hasSpecial := false
	for _, c := range password {
		if c >= '0' && c <= '9' {
			hasNumber = true
		}
		if (c >= '!' && c <= '/') || (c >= ':' && c <= '@') || (c >= '[' && c <= '`') || (c >= '{' && c <= '~') {
			hasSpecial = true
		}
	}
	if !hasNumber || !hasSpecial {
		return ErrWeakPassword
	}
	return nil
}

func (s *AuthService) getUserByUsername(ctx context.Context, username string) (*User, error) {
	u := &User{}
	var lockedUntil, lastLoginAt sql.NullTime
	var lastLoginIP sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT id, username, email, password_hash, role, group_id, is_active, is_locked, locked_until,
		       failed_login_attempts, last_login_at, last_login_ip, created_at, updated_at
		FROM users WHERE (username = $1 OR email = $1) AND deleted_at IS NULL
	`, username).Scan(
		&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.GroupID,
		&u.IsActive, &u.IsLocked, &lockedUntil, &u.FailedLoginAttempts,
		&lastLoginAt, &lastLoginIP, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if lockedUntil.Valid {
		u.LockedUntil = &lockedUntil.Time
	}
	if lastLoginAt.Valid {
		u.LastLoginAt = &lastLoginAt.Time
	}
	if lastLoginIP.Valid {
		u.LastLoginIP = lastLoginIP.String
	}
	return u, nil
}

func (s *AuthService) getUserByID(ctx context.Context, id string) (*User, error) {
	u := &User{}
	var lockedUntil, lastLoginAt sql.NullTime
	var lastLoginIP sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT id, username, email, password_hash, role, group_id, is_active, is_locked, locked_until,
		       failed_login_attempts, last_login_at, last_login_ip, created_at, updated_at
		FROM users WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(
		&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.GroupID,
		&u.IsActive, &u.IsLocked, &lockedUntil, &u.FailedLoginAttempts,
		&lastLoginAt, &lastLoginIP, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if lockedUntil.Valid {
		u.LockedUntil = &lockedUntil.Time
	}
	if lastLoginAt.Valid {
		u.LastLoginAt = &lastLoginAt.Time
	}
	if lastLoginIP.Valid {
		u.LastLoginIP = lastLoginIP.String
	}
	return u, nil
}

func (s *AuthService) checkUserExists(ctx context.Context, username, email string) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM users WHERE (username = $1 OR email = $2) AND deleted_at IS NULL
	`, username, email).Scan(&count)
	return count > 0, err
}

func (s *AuthService) incrementFailedAttempts(ctx context.Context, userID string) {
	_, err := s.db.ExecContext(ctx, `
		UPDATE users SET failed_login_attempts = failed_login_attempts + 1,
		is_locked = CASE WHEN failed_login_attempts + 1 >= $1 THEN true ELSE is_locked END,
		locked_until = CASE WHEN failed_login_attempts + 1 >= $1 THEN NOW() + INTERVAL '15 minutes' ELSE locked_until END,
		updated_at = NOW()
		WHERE id = $2
	`, s.config.MaxLoginAttempts, userID)
	if err == nil {
		lockedAccounts.Set(getCurrentLockedCount(ctx, s.db))
	}
}

func (s *AuthService) resetFailedAttempts(ctx context.Context, userID string) {
	s.db.ExecContext(ctx, `
		UPDATE users SET failed_login_attempts = 0, is_locked = false, locked_until = NULL, updated_at = NOW() WHERE id = $1
	`, userID)
}

func (s *AuthService) updateLastLogin(ctx context.Context, userID, ip string) {
	s.db.ExecContext(ctx, `UPDATE users SET last_login_at = NOW(), last_login_ip = $1, updated_at = NOW() WHERE id = $2`, ip, userID)
}

func (s *AuthService) generateTokens(user *User) (accessToken, refreshToken string, err error) {
	now := time.Now()

	claims := Claims{
		UserID:   user.ID,
		Username: user.Username,
		Role:     user.Role,
		GroupID:  user.GroupID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(s.config.AccessTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "student-platform",
			Subject:   user.ID,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	accessToken, err = token.SignedString([]byte(s.config.JWTSecret))
	if err != nil {
		return "", "", err
	}

	refreshBytes := make([]byte, 32)
	if _, err := rand.Read(refreshBytes); err != nil {
		return "", "", err
	}
	refreshToken = hex.EncodeToString(refreshBytes)

	return accessToken, refreshToken, nil
}

func (s *AuthService) validateToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(s.config.JWTSecret), nil
	})
	if err != nil {
		return nil, err
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrUnauthorized
	}

	return claims, nil
}

func (s *AuthService) hasRequiredRole(userRole Role, requiredRoleStr string) bool {
	if requiredRoleStr == "" {
		return true
	}
	requiredRole := Role(requiredRoleStr)

	roleHierarchy := map[Role]int{
		RoleSuperAdmin: 100,
		RoleAdmin:      80,
		RoleTeacher:    60,
		RoleStudent:    40,
		RoleAuditor:    20,
	}

	userLevel, ok := roleHierarchy[userRole]
	if !ok {
		return false
	}
	requiredLevel, ok := roleHierarchy[requiredRole]
	if !ok {
		return false
	}

	return userLevel >= requiredLevel
}

func (s *AuthService) saveSession(ctx context.Context, session *Session) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (user_id, access_token, refresh_token, user_agent, ip_address, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, session.UserID, session.AccessToken, session.RefreshToken, session.UserAgent, session.IPAddress, session.ExpiresAt)
	if err != nil {
		return err
	}

	rdbKey := fmt.Sprintf("session:%s", session.RefreshToken)
	sessionData, _ := json.Marshal(session)
	s.redis.Set(ctx, rdbKey, sessionData, time.Until(session.ExpiresAt))

	return nil
}

func (s *AuthService) getSessionByRefreshToken(ctx context.Context, refreshToken string) (*Session, error) {
	rdbKey := fmt.Sprintf("session:%s", refreshToken)
	data, err := s.redis.Get(ctx, rdbKey).Bytes()
	if err == nil {
		var session Session
		if json.Unmarshal(data, &session) == nil {
			return &session, nil
		}
	}

	session := &Session{}
	var revokedAt sql.NullTime
	err = s.db.QueryRowContext(ctx, `
		SELECT id, user_id, access_token, refresh_token, user_agent, ip_address, expires_at, created_at, revoked_at
		FROM sessions WHERE refresh_token = $1
	`, refreshToken).Scan(
		&session.ID, &session.UserID, &session.AccessToken, &session.RefreshToken,
		&session.UserAgent, &session.IPAddress, &session.ExpiresAt, &session.CreatedAt, &revokedAt,
	)
	if err != nil {
		return nil, err
	}
	if revokedAt.Valid {
		session.RevokedAt = &revokedAt.Time
	}

	return session, nil
}

func (s *AuthService) countActiveSessions(ctx context.Context, userID string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > NOW()
	`, userID).Scan(&count)
	return count, err
}

func (s *AuthService) revokeSession(ctx context.Context, sessionID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = NOW() WHERE id = $1`, sessionID)
	return err
}

func (s *AuthService) revokeSessionByToken(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = NOW() WHERE access_token = $1`, token)
	return err
}

func (s *AuthService) blacklistToken(ctx context.Context, token string, ttl time.Duration) {
	s.redis.Set(ctx, fmt.Sprintf("blacklist:%s", token), "1", ttl)
}

func (s *AuthService) isTokenBlacklisted(ctx context.Context, token string) bool {
	exists, _ := s.redis.Exists(ctx, fmt.Sprintf("blacklist:%s", token)).Result()
	return exists > 0
}

func (s *AuthService) AuditLog(ctx context.Context, userID, action string, details map[string]interface{}) {
	go func() {
		detailsJSON, _ := json.Marshal(details)
		s.db.ExecContext(context.Background(), `
			INSERT INTO audit_logs (user_id, action, details, ip_address, user_agent)
			VALUES ($1, $2, $3, $4, $5)
		`, userID, action, detailsJSON, details["ip"], details["user_agent"])
	}()
}

func generateRandomPassword(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes)[:length], nil
}

func getGaugeValue(g prometheus.Gauge) float64 {
	var val float64
	metric := &dto.Metric{}
	if err := g.Write(metric); err == nil && metric.Gauge != nil {
		val = metric.Gauge.GetValue()
	}
	return val
}

func getGaugeValues(g *prometheus.GaugeVec) map[string]float64 {
	result := make(map[string]float64)
	ch := make(chan prometheus.Metric, 16)
	go func() {
		g.Collect(ch)
		close(ch)
	}()
	for m := range ch {
		var metric dto.Metric
		if err := m.Write(&metric); err == nil && metric.Gauge != nil {
			labels := make([]string, 0, len(metric.Label))
			for _, l := range metric.Label {
				labels = append(labels, l.GetValue())
			}
			result[fmt.Sprintf("%v", labels)] = metric.Gauge.GetValue()
		}
	}
	return result
}

func getCurrentLockedCount(ctx context.Context, db *sql.DB) float64 {
	var count int
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE is_locked = true AND deleted_at IS NULL`).Scan(&count)
	return float64(count)
}

// Projects

func (s *AuthService) ListProjects(ctx context.Context, userID string) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, name, description, status, port, created_at, updated_at
		FROM projects WHERE user_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []Project
	for rows.Next() {
		var p Project
		var port *int
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.Description, &p.Status, &port, &p.CreatedAt, &p.UpdatedAt); err != nil {
			continue
		}
		p.Port = port
		projects = append(projects, p)
	}
	return projects, nil
}

func (s *AuthService) CreateProject(ctx context.Context, userID string, req CreateProjectRequest) (*Project, error) {
	var p Project
	var port *int
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO projects (user_id, name, description, status)
		VALUES ($1, $2, $3, 'creating')
		RETURNING id, user_id, name, description, status, port, created_at, updated_at
	`, userID, req.Name, req.Description).Scan(
		&p.ID, &p.UserID, &p.Name, &p.Description, &p.Status, &port, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		s.log.Error("create project failed", "error", err, "user_id", userID)
		return nil, err
	}
	p.Port = port

	s.log.Info("project created", "project_id", p.ID, "user_id", userID, "name", p.Name)

	go s.deployProject(context.Background(), p)

	return &p, nil
}

func (s *AuthService) GetProject(ctx context.Context, id, userID string) (*Project, error) {
	var p Project
	var port *int
	err := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, name, description, status, port, created_at, updated_at
		FROM projects WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
	`, id, userID).Scan(
		&p.ID, &p.UserID, &p.Name, &p.Description, &p.Status, &port, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	p.Port = port
	return &p, nil
}

func (s *AuthService) DeleteProject(ctx context.Context, id, userID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE projects SET deleted_at = NOW() WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		s.log.Error("delete project failed", "error", err, "project_id", id)
		return err
	}
	s.log.Info("project deleted", "project_id", id, "user_id", userID)
	return nil
}

func (s *AuthService) StartProject(ctx context.Context, id, userID string) (*Project, error) {
	_, err := s.db.ExecContext(ctx, `
		UPDATE projects SET status = 'running', updated_at = NOW() WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
	`, id, userID)
	if err != nil {
		return nil, err
	}
	s.log.Info("project started", "project_id", id, "user_id", userID)
	return s.GetProject(ctx, id, userID)
}

func (s *AuthService) StopProject(ctx context.Context, id, userID string) (*Project, error) {
	_, err := s.db.ExecContext(ctx, `
		UPDATE projects SET status = 'stopped', updated_at = NOW() WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
	`, id, userID)
	if err != nil {
		return nil, err
	}
	s.log.Info("project stopped", "project_id", id, "user_id", userID)
	return s.GetProject(ctx, id, userID)
}

func (s *AuthService) deployProject(ctx context.Context, p Project) {
	s.log.Info("deploying project", "project_id", p.ID, "name", p.Name)

	port := 3100 + int(p.ID[0])%100
	_, err := s.db.ExecContext(ctx, `
		UPDATE projects SET status = 'running', port = $1, updated_at = NOW() WHERE id = $2
	`, port, p.ID)
	if err != nil {
		s.log.Error("deploy project failed", "error", err, "project_id", p.ID)
		s.db.ExecContext(ctx, `UPDATE projects SET status = 'error', updated_at = NOW() WHERE id = $1`, p.ID)
		return
	}

	s.log.Info("project deployed",
		"project_id", p.ID,
		"name", p.Name,
		"port", port,
		"url", fmt.Sprintf("http://localhost:%d", port),
	)
}
